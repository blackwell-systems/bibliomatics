// Package driver renders a publication with the unmodified Vivliostyle
// viewer in a pinned Chromium browser, without the Vivliostyle CLI. It
// serves the document and the viewer with a static HTTP server, drives the
// browser over the Chrome DevTools Protocol on --remote-debugging-pipe,
// talks to the viewer only through its URL parameters, its coreViewer
// global and the DOM, prints with Page.printToPDF and completes the printed
// PDF itself (page boundaries, document information, catalog entries and
// the outline; see PostProcess), writing the whole file anew. One Browser
// may run several renders at once, each in its own tab, and renders may
// share one Server.
//
// Research preview (D0 of docs/architecture/renderer-driver-design.md): it
// is used only when a configuration opts in.
package driver

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
)

// conn is a CDP connection over the browser's debugging pipe: NUL-delimited
// JSON messages, commands on one pipe and responses and events on the other.
type conn struct {
	w      io.Writer
	mu     sync.Mutex
	nextID int64

	pmu     sync.Mutex
	pending map[int64]chan message
	err     error
	done    chan struct{}

	hmu      sync.Mutex
	handlers map[string]map[int]func(message) // by CDP session ID ("" is the browser), then subscription
	nextSub  int
}

type message struct {
	ID        int64           `json:"id,omitempty"`
	Method    string          `json:"method,omitempty"`
	Params    json.RawMessage `json:"params,omitempty"`
	Result    json.RawMessage `json:"result,omitempty"`
	Error     *cdpError       `json:"error,omitempty"`
	SessionID string          `json:"sessionId,omitempty"`
}

type cdpError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *cdpError) Error() string { return fmt.Sprintf("cdp error %d: %s", e.Code, e.Message) }

func newConn(r io.Reader, w io.Writer) *conn {
	c := &conn{w: w, pending: map[int64]chan message{}, done: make(chan struct{}), handlers: map[string]map[int]func(message){}}
	go c.read(r)
	return c
}

func (c *conn) read(r io.Reader) {
	br := bufio.NewReaderSize(r, 1<<20)
	var err error
	for {
		var raw []byte
		raw, err = br.ReadBytes(0)
		if err != nil {
			break
		}
		var m message
		if err = json.Unmarshal(raw[:len(raw)-1], &m); err != nil {
			break
		}
		if m.ID != 0 {
			c.pmu.Lock()
			ch := c.pending[m.ID]
			delete(c.pending, m.ID)
			c.pmu.Unlock()
			if ch != nil {
				ch <- m
			}
			continue
		}
		c.hmu.Lock()
		var hs []func(message)
		for _, h := range c.handlers[m.SessionID] {
			hs = append(hs, h)
		}
		c.hmu.Unlock()
		for _, h := range hs {
			h(m)
		}
	}
	c.pmu.Lock()
	c.err = fmt.Errorf("browser connection closed: %w", err)
	for id, ch := range c.pending {
		close(ch)
		delete(c.pending, id)
	}
	c.pmu.Unlock()
	close(c.done)
}

// subscribe installs a function that receives the events of one session
// and returns the function that removes it. Each tab has its own session,
// so concurrent renders never see each other's events; several
// subscribers may share a session (the browser's, ""). A handler runs on
// the reading goroutine and must not block.
func (c *conn) subscribe(session string, h func(message)) func() {
	c.hmu.Lock()
	c.nextSub++
	id := c.nextSub
	if c.handlers[session] == nil {
		c.handlers[session] = map[int]func(message){}
	}
	c.handlers[session][id] = h
	c.hmu.Unlock()
	return func() {
		c.hmu.Lock()
		delete(c.handlers[session], id)
		if len(c.handlers[session]) == 0 {
			delete(c.handlers, session)
		}
		c.hmu.Unlock()
	}
}

// call sends one command and waits for its response.
func (c *conn) call(session, method string, params, result any) error {
	return c.callContext(context.Background(), session, method, params, result)
}

// callContext is call that gives up when ctx is done; a response that
// arrives later is dropped.
func (c *conn) callContext(ctx context.Context, session, method string, params, result any) error {
	c.mu.Lock()
	c.nextID++
	id := c.nextID
	ch := make(chan message, 1)
	c.pmu.Lock()
	if c.err != nil {
		c.pmu.Unlock()
		c.mu.Unlock()
		return c.err
	}
	c.pending[id] = ch
	c.pmu.Unlock()
	payload := map[string]any{"id": id, "method": method}
	if params != nil {
		payload["params"] = params
	}
	if session != "" {
		payload["sessionId"] = session
	}
	b, err := json.Marshal(payload)
	if err == nil {
		_, err = c.w.Write(append(b, 0))
	}
	c.mu.Unlock()
	if err != nil {
		c.forget(id)
		return err
	}
	var m message
	var ok bool
	select {
	case m, ok = <-ch:
	case <-ctx.Done():
		c.forget(id)
		return fmt.Errorf("%s: %w", method, ctx.Err())
	}
	if !ok {
		c.pmu.Lock()
		defer c.pmu.Unlock()
		if c.err != nil {
			return c.err
		}
		return errors.New("browser connection closed")
	}
	if m.Error != nil {
		return fmt.Errorf("%s: %w", method, m.Error)
	}
	if result != nil && len(m.Result) > 0 {
		return json.Unmarshal(m.Result, result)
	}
	return nil
}

func (c *conn) forget(id int64) {
	c.pmu.Lock()
	delete(c.pending, id)
	c.pmu.Unlock()
}

// closed reports whether the connection to the browser has ended.
func (c *conn) closed() bool {
	select {
	case <-c.done:
		return true
	default:
		return false
	}
}
