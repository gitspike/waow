package main

import (
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/gitspike/waow/internal/app"
	"github.com/gitspike/waow/internal/home"
)

// replayPort is the usual port of the local replay page.
const replayPort = 8737

func newReplayServer(open func(link string) (*app.Env, error)) *http.Server {
	lib := &app.Library{Home: home.Find(), Open: open}
	return &http.Server{Handler: lib.Handler(), ReadHeaderTimeout: 5 * time.Second}
}

// replayPage is the local page inside the MCP server, so that links in answers work. It starts
// with the first answer that has a link, and stops with the MCP server.
type replayPage struct {
	port int
	open func(link string) (*app.Env, error)
	mu   sync.Mutex
	base string
}

// url gives the address of the page. path is a page that must be there: if the port already has
// a waow page with it (from `waow replay`, or another chat), that one is used.
func (p *replayPage) url(path string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.base != "" && answers(p.base+path) {
		return p.base, nil
	}
	usual := fmt.Sprintf("http://127.0.0.1:%d", p.port)
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p.port))
	if err != nil {
		if answers(usual + path) {
			p.base = usual
			return usual, nil
		}
		// another program has the port
		if ln, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
			return "", err
		}
	}
	srv := newReplayServer(p.open)
	go func() { _ = srv.Serve(ln) }()
	p.base = "http://" + ln.Addr().String()
	return p.base, nil
}

func answers(url string) bool {
	c := http.Client{Timeout: 10 * time.Second} // the first view of a pull also reads its pictures
	r, err := c.Get(url)
	if err != nil {
		return false
	}
	defer r.Body.Close()
	return r.StatusCode == http.StatusOK
}
