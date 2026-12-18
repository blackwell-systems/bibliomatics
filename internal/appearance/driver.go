package appearance

import (
	"context"
	"errors"
	"fmt"
	"os"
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
	mark := time.Now()
	session, err := o.NewDriver(ctx, c, inst)
	m.time("browser", &mark)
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
	mark := time.Now()
	var docs []*Document
	var names []string
	for _, a := range order {
		d, err := Load(c.Path(a.Entry))
		if err != nil {
			return err
		}
		docs, names = append(docs, d), append(names, a.Name)
	}
	m.time("load", &mark)
	set, err := CheckRoles(docs, names)
	m.time("roles", &mark)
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
	prepared, err := NewDriverSet(set, docs)
	if err != nil {
		return err
	}
	m.time("driver_set", &mark)
	ds := prepared.For(docs[0].HTML)
	ds.FullResidue = c.Residue == ResidueFull
	res, err := session.RenderSet(ctx, c.Path(order[0].Entry), prepared.Overlay, ds)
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
	if m.Timings == nil {
		m.Timings = map[string]float64{}
	}
	for k, v := range res.Seconds {
		m.Timings["driver."+k] = v
	}
	mark = time.Now()
	targets := set.SentinelColors()
	for _, a := range order {
		r, d := results[a.Name], res.Appearances[a.Name]
		if d != nil {
			for k, v := range d.Phases {
				m.Timings[a.Name+"."+k] = v
			}
			if d.Checks != nil {
				for k, v := range d.Checks.Milliseconds {
					m.Timings[a.Name+".page."+k] = v / 1000
				}
			}
		}
		mark = time.Now()
		if d != nil && len(d.Refused) == 0 && d.PDF != nil {
			// Fail closed: no sentinel color may reach a printed page, even
			// one the in-page residue check could not see.
			if leak := sentinelLeak(d.PDF, targets); leak != "" {
				d.Refused = append(d.Refused, leak)
			}
		}
		m.time(a.Name+".scan", &mark)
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
		m.time(a.Name+".write", &mark)
		if r.Gates == nil {
			r.Gates = map[string]Gate{}
		}
		detail := fmt.Sprintf("none of %d sentinel colors printed", len(targets))
		if d.Checks != nil {
			mode := ResidueNarrow
			if ds.FullResidue {
				mode = ResidueFull
			}
			detail += fmt.Sprintf("; %d inline values and %d style rule values rewritten; residue check %s: %d narrow, %d in all",
				d.Checks.Replaced, d.Checks.ReplacedRules, mode, d.Checks.NarrowCount, d.Checks.ResidueCount)
		}
		r.Gates[sentinelGate] = Gate{Status: "passed", Detail: detail}
		r.Method = "derived"
		if a.Name == c.Primary {
			r.Method = "primary"
		}
	}
	return nil
}

// sentinelGate names the printed-PDF sentinel scan of a role-derived output.
const sentinelGate = "sentinel_scan"

// sentinelLeak scans a printed PDF for sentinel colors and describes what
// it found ("" when none and the PDF could be read).
func sentinelLeak(pdf []byte, targets [][3]float64) string {
	hits, err := driver.FindColors(pdf, targets)
	if err != nil {
		return "sentinel scan could not read the printed PDF: " + err.Error()
	}
	if len(hits) == 0 {
		return ""
	}
	h := hits[0]
	return fmt.Sprintf("%d sentinel colors printed (first in object %d, %s %.4f %.4f %.4f)", len(hits), h.Object, h.Where,
		h.Color[0], h.Color[1], h.Color[2])
}
