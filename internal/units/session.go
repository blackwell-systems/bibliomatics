package units

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/driver"
)

// BrowserUsage records the one browser a units build rendered with.
type BrowserUsage struct {
	// Tabs is the most renders that ran at the same time.
	Tabs int `json:"max_concurrent_tabs"`
	// Renders counts every render the browser made in the build.
	Renders int `json:"renders"`
	// PeakRSSMB is the largest sampled resident memory of the browser's
	// process group, in MiB (zero where process groups are unavailable).
	PeakRSSMB float64 `json:"peak_rss_mib"`
	// IdleRSSMB is the group's resident memory right after launch.
	IdleRSSMB float64 `json:"idle_rss_mib"`
	// PeakTabs is the number of renders running when the peak was sampled.
	PeakTabs int `json:"tabs_at_peak"`
	// Samples counts memory samples (about four a second while rendering).
	Samples int `json:"samples"`
}

// renderSession starts the browser and the shared server on first use, so a
// build whose units all hit the cache launches neither.
type renderSession struct {
	ctx       context.Context
	browser   string
	port      int
	dir       string
	viewerLib string

	once    sync.Once
	err     error
	b       *driver.Browser
	srv     *driver.Server
	version string

	mu     sync.Mutex
	active int
	use    BrowserUsage
	stop   chan struct{}
	done   chan struct{}
}

func (s *renderSession) start() (*driver.Browser, *driver.Server, error) {
	s.once.Do(func() {
		srv, err := driver.StartServer(s.port, s.dir, s.viewerLib)
		if err != nil {
			s.err = fmt.Errorf("server: %w", err)
			return
		}
		b, err := driver.Launch(s.ctx, s.browser)
		if err != nil {
			srv.Close()
			s.err = fmt.Errorf("browser: %w", err)
			return
		}
		s.b, s.srv = b, srv
		s.version, _ = b.Version()
		if driver.ProcessGroup {
			s.use.IdleRSSMB = groupRSS(b.PID())
			s.stop, s.done = make(chan struct{}), make(chan struct{})
			go s.sample(b.PID())
		}
	})
	return s.b, s.srv, s.err
}

// enter counts one running render until the returned function is called.
func (s *renderSession) enter() func() {
	s.mu.Lock()
	s.active++
	s.use.Renders++
	if s.active > s.use.Tabs {
		s.use.Tabs = s.active
	}
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		s.active--
		s.mu.Unlock()
	}
}

func (s *renderSession) sample(pid int) {
	defer close(s.done)
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-s.stop:
			return
		case <-tick.C:
			rss := groupRSS(pid)
			s.mu.Lock()
			s.use.Samples++
			if rss > s.use.PeakRSSMB {
				s.use.PeakRSSMB, s.use.PeakTabs = rss, s.active
			}
			s.mu.Unlock()
		}
	}
}

// usage is the browser's record, or nil when no unit rendered.
func (s *renderSession) usage() *BrowserUsage {
	if s.b == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	u := s.use
	return &u
}

// close stops sampling, the browser and the server.
func (s *renderSession) close() {
	if s.stop != nil {
		close(s.stop)
		<-s.done
		s.stop = nil
	}
	if s.b != nil {
		s.b.Close()
	}
	if s.srv != nil {
		s.srv.Close()
	}
}

// record adds the browser's identity and usage to the manifest.
func (s *renderSession) record(m *Manifest) {
	if s.b != nil {
		m.Toolchain["browser"] = s.version
		m.Browser = s.usage()
	}
}
