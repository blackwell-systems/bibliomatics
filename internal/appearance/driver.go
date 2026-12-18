package appearance

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/driver"
)

// DriverSession renders entries in one persistent browser.
type DriverSession interface {
	Render(ctx context.Context, entry string) ([]byte, error)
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

func (s *browserSession) Close() { s.b.Close() }

func newBrowserSession(ctx context.Context, c *Config, inst driver.Installation) (DriverSession, error) {
	b, err := driver.Launch(ctx, c.Command(c.Renderer.Browser))
	if err != nil {
		return nil, err
	}
	if err := inst.CheckBrowser(b); err != nil {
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
	m.Engine, m.Driver = EngineDriver, &inst
	for _, a := range c.Appearances {
		r := results[a.Name]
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
