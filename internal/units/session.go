package units

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/driver"
)

// BrowserUsage records the browsers a units build rendered with.
type BrowserUsage struct {
	// Browsers is how many browsers the build launched.
	Browsers int `json:"browsers"`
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
	// Relaunches counts browsers replaced after they exited.
	Relaunches int `json:"relaunches,omitempty"`
	// Samples counts memory samples (about four a second while rendering).
	Samples int `json:"samples"`
}

// renderSession starts the browsers and the shared server on first use, so a
// build whose units all hit the cache launches neither. Renders run as
// concurrent tabs, each in the browser with the fewest running.
type renderSession struct {
	ctx       context.Context
	browser   string
	count     int // browsers to launch
	port      int
	dir       string
	viewerLib string

	once     sync.Once
	err      error
	browsers []*driver.Browser
	srv      *driver.Server
	version  string

	mu     sync.Mutex
	active []int
	use    BrowserUsage
	stop   chan struct{}
	done   chan struct{}
}

func (s *renderSession) launch() {
	srv, err := driver.StartServer(s.port, s.dir, s.viewerLib)
	if err != nil {
		s.err = fmt.Errorf("server: %w", err)
		return
	}
	s.srv = srv
	for i := 0; i < s.count; i++ {
		b, err := driver.Launch(s.ctx, s.browser)
		if err != nil {
			s.err = fmt.Errorf("browser: %w", err)
			return
		}
		s.browsers = append(s.browsers, b)
	}
	s.active = make([]int, len(s.browsers))
	s.version, _ = s.browsers[0].Version()
	s.use.Browsers = len(s.browsers)
	if driver.ProcessGroup {
		s.use.IdleRSSMB = s.rss()
		s.stop, s.done = make(chan struct{}), make(chan struct{})
		go s.sample()
	}
}

// acquire returns the browser to render in and the shared server, and a
// function to call when the render ends.
func (s *renderSession) acquire() (*driver.Browser, *driver.Server, func(), error) {
	s.once.Do(s.launch)
	if s.err != nil {
		return nil, nil, nil, s.err
	}
	s.mu.Lock()
	k := 0
	for i := range s.active {
		if s.active[i] < s.active[k] {
			k = i
		}
	}
	// A browser that exited (its renders failed with a driver.CrashError)
	// is replaced before it is given another render.
	if !s.browsers[k].Alive() {
		b, err := driver.Launch(s.ctx, s.browser)
		if err != nil {
			s.mu.Unlock()
			return nil, nil, nil, fmt.Errorf("browser relaunch: %w", err)
		}
		s.browsers[k].Close()
		s.browsers[k] = b
		s.use.Relaunches++
	}
	s.active[k]++
	s.use.Renders++
	running := 0
	for _, n := range s.active {
		running += n
	}
	if running > s.use.Tabs {
		s.use.Tabs = running
	}
	s.mu.Unlock()
	return s.browsers[k], s.srv, func() {
		s.mu.Lock()
		s.active[k]--
		s.mu.Unlock()
	}, nil
}

func (s *renderSession) rss() float64 {
	s.mu.Lock()
	browsers := append([]*driver.Browser(nil), s.browsers...)
	s.mu.Unlock()
	total := 0.0
	for _, b := range browsers {
		total += groupRSS(b.PID())
	}
	return total
}

func (s *renderSession) sample() {
	defer close(s.done)
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-s.stop:
			return
		case <-tick.C:
			rss := s.rss()
			s.mu.Lock()
			s.use.Samples++
			if rss > s.use.PeakRSSMB {
				running := 0
				for _, n := range s.active {
					running += n
				}
				s.use.PeakRSSMB, s.use.PeakTabs = rss, running
			}
			s.mu.Unlock()
		}
	}
}

// usage is the browsers' record, or nil when no unit rendered.
func (s *renderSession) usage() *BrowserUsage {
	if len(s.browsers) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	u := s.use
	return &u
}

// close stops sampling, the browsers and the server.
func (s *renderSession) close() {
	if s.stop != nil {
		close(s.stop)
		<-s.done
		s.stop = nil
	}
	for _, b := range s.browsers {
		b.Close()
	}
	if s.srv != nil {
		s.srv.Close()
	}
}

// record adds the browser's identity and usage to the manifest.
func (s *renderSession) record(m *Manifest) {
	if len(s.browsers) > 0 {
		m.Toolchain["browser"] = s.version
		m.Browser = s.usage()
	}
}
