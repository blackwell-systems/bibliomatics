package appearance

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/driver"
)

// DriverSession renders entries in one persistent browser.
type DriverSession interface {
	Render(ctx context.Context, entry string) ([]byte, error)
	// RenderSet lays entry out once with overlay and prints every appearance.
	RenderSet(ctx context.Context, entry string, overlay map[string][]byte, set *driver.Set) (*driver.Result, error)
	Close()
}

type browserSession struct {
	b    *driver.Browser
	inst driver.Installation
	port int
	wait time.Duration
}

func (s *browserSession) Render(ctx context.Context, entry string) ([]byte, error) {
	r, err := driver.Render(ctx, s.b, driver.Options{Entry: entry, Port: s.port, ViewerLib: s.inst.Lib, Timeout: s.wait})
	if err != nil {
		return nil, err
	}
	return r.PDF, nil
}

func (s *browserSession) RenderSet(ctx context.Context, entry string, overlay map[string][]byte, set *driver.Set) (*driver.Result, error) {
	return driver.Render(ctx, s.b, driver.Options{Entry: entry, Port: s.port, ViewerLib: s.inst.Lib, Timeout: s.wait,
		Overlay: overlay, Set: set})
}

func (s *browserSession) Close() { s.b.Close() }

// Installation is the supported viewer entry for the session's browser.
func (s *browserSession) Installation() driver.Installation { return s.inst }

func newBrowserSession(ctx context.Context, c *Config, inst driver.Installation) (DriverSession, error) {
	b, err := driver.Launch(ctx, c.Command(c.Renderer.Browser))
	if err != nil {
		return nil, err
	}
	inst, err = inst.ForBrowser(b)
	if err != nil {
		b.Close()
		return nil, err
	}
	return &browserSession{b: b, inst: inst, port: c.Port, wait: time.Duration(c.Renderer.TimeoutSeconds) * time.Second}, nil
}

// renderWithDriver renders every appearance separately with the renderer
// driver. It returns false, with the reason in the manifest, when the driver
// cannot be used for this configuration; the caller then uses the CLI.
func renderWithDriver(ctx context.Context, c *Config, o Options, m *Manifest, results map[string]*Result) (bool, error) {
	refuse := func(reason string) (bool, error) {
		m.DriverRefused = reason
		return false, nil
	}
	if len(c.CLIArgs) > 0 {
		return refuse("cli_args cannot be passed to the renderer driver")
	}
	if c.Mode != ModeRelease {
		return refuse("the renderer driver does not print draft-untagged output yet")
	}
	inst, err := driver.ResolveViewer(c.Path(c.Renderer.Dir))
	var refusal *driver.Refusal
	if errors.As(err, &refusal) {
		return refuse(refusal.Reason)
	}
	if err != nil {
		return false, err
	}
	session, err := o.NewDriver(ctx, c, inst)
	if errors.As(err, &refusal) {
		return refuse(refusal.Reason)
	}
	if err != nil {
		return refuse(fmt.Sprintf("browser: %v", err))
	}
	defer session.Close()
	// The entry for the browser actually running, when the session knows it.
	if known, ok := session.(interface{ Installation() driver.Installation }); ok {
		inst = known.Installation()
	}
	m.Engine, m.Driver = EngineDriver, &inst
	if c.Derive == DeriveRoles {
		if err := deriveRoles(ctx, c, o, m, results, session); err != nil {
			return true, err
		}
	}
	for _, a := range c.Appearances {
		r := results[a.Name]
		if r.Method != "none" || (c.Derive == DeriveRoles && o.NoFallback) {
			continue
		}
		pdf, err := session.Render(ctx, c.Path(a.Entry))
		if err != nil {
			m.Failures = append(m.Failures, fmt.Sprintf("%s: driver render failed: %v", a.Name, err))
			continue
		}
		if err := os.WriteFile(partialPath(r.Output), pdf, 0o644); err != nil {
			return true, err
		}
		r.Method = "separate"
	}
	return true, nil
}

// deriveRoles lays out once with the sentinel palette and prints every
// appearance by role. Refused appearances keep Method "none" with the
// reason; the caller renders them separately unless NoFallback is set.
func deriveRoles(ctx context.Context, c *Config, o Options, m *Manifest, results map[string]*Result, session DriverSession) error {
	m.Derive = DeriveRoles
	order := []Spec{c.Appearance(c.Primary)}
	for _, a := range c.Appearances {
		if a.Name != c.Primary {
			order = append(order, a)
		}
	}
	var docs []*Document
	var names []string
	for _, a := range order {
		d, err := Load(c.Path(a.Entry))
		if err != nil {
			return err
		}
		docs, names = append(docs, d), append(names, a.Name)
	}
	set, err := CheckRoles(docs, names)
	var refusal *Refusal
	if errors.As(err, &refusal) {
		m.RolesRefused = refusal.Reason
		for _, a := range order {
			results[a.Name].Refused = "roles: " + refusal.Reason
		}
		if o.NoFallback {
			m.Failures = append(m.Failures, "roles: refused: "+refusal.Reason)
		}
		return nil
	}
	if err != nil {
		return err
	}
	m.Roles = set
	overlay := map[string][]byte{}
	for href, text := range set.Sheets {
		overlay[path.Clean(href)] = []byte(text)
	}
	ds := &driver.Set{Sentinels: set.Sentinels()}
	for i, a := range order {
		inline := map[string]string{}
		for from, to := range set.Images[a.Name] {
			du, err := dataURL(filepath.Join(docs[i].Dir, filepath.FromSlash(to)))
			if err != nil {
				return err
			}
			inline[from] = du
		}
		count := themedImageCount(docs[0].HTML, inline)
		ds.Appearances = append(ds.Appearances, driver.Appearance{Name: a.Name, Replace: set.Replacements(i),
			Images: inline, ImageCount: count})
	}
	res, err := session.RenderSet(ctx, c.Path(order[0].Entry), overlay, ds)
	if err != nil {
		m.RolesRefused = "sentinel layout failed: " + err.Error()
		for _, a := range order {
			results[a.Name].Refused = m.RolesRefused
		}
		if o.NoFallback {
			m.Failures = append(m.Failures, "roles: "+m.RolesRefused)
		}
		return nil
	}
	m.Geometry = res.Geometry
	for _, a := range order {
		r, d := results[a.Name], res.Appearances[a.Name]
		if d == nil || len(d.Refused) > 0 || d.PDF == nil {
			reason := "not printed"
			if d != nil && len(d.Refused) > 0 {
				reason = strings.Join(d.Refused, "; ")
			}
			r.Refused = "roles: " + reason
			if o.NoFallback {
				m.Failures = append(m.Failures, fmt.Sprintf("%s: refused: %s", a.Name, r.Refused))
			}
			continue
		}
		if err := os.WriteFile(partialPath(r.Output), d.PDF, 0o644); err != nil {
			return err
		}
		r.Method = "derived"
		if a.Name == c.Primary {
			r.Method = "primary"
		}
	}
	return nil
}
