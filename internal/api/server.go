package api

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"
	"syscall"
	"time"
)

// Server listens on one port at a time, and can move while the app runs.
type Server struct {
	Handler http.Handler

	mu      sync.Mutex
	current *http.Server
	port    int
	network bool
}

// Listen moves to the port, open to other machines if network is set. If that fails, the old one keeps working.
func (s *Server) Listen(port int, network bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current != nil && s.port == port && s.network == network {
		return nil
	}
	old := s.current
	if old != nil && s.port == port {
		old.Close() // the same port can't be opened twice
	}
	l, err := open(port, network)
	if err != nil {
		if old != nil && s.port == port {
			s.current = nil
			if l, again := open(s.port, s.network); again == nil {
				s.serve(l)
			}
		}
		// Go doesn't translate the Windows error, 10048.
		if errors.Is(err, syscall.EADDRINUSE) || errors.Is(err, syscall.Errno(10048)) {
			return fmt.Errorf("port %d is used by another program", port)
		}
		return fmt.Errorf("port %d can't be opened: %w", port, err)
	}
	if old != nil {
		old.Close()
	}
	s.port, s.network = port, network
	s.serve(l)
	return nil
}

// Listening says whether anything can be posted.
func (s *Server) Listening() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.current != nil
}

func open(port int, network bool) (net.Listener, error) {
	local, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil || !network {
		return local, err
	}
	// macOS would let 0.0.0.0 share the port with a program on 127.0.0.1, so that was tried first.
	local.Close()
	return net.Listen("tcp4", fmt.Sprintf("0.0.0.0:%d", port))
}

func (s *Server) serve(l net.Listener) {
	s.current = &http.Server{Handler: s.Handler, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: time.Minute}
	go s.current.Serve(l)
}

func (s *Server) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current != nil {
		s.current.Close()
		s.current = nil
	}
}

// Running says whether chyron, and not some other program, answers on the port of this computer.
func Running(port int) bool {
	c := http.Client{Timeout: time.Second}
	r, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d/topics", port))
	if err != nil {
		return false
	}
	r.Body.Close()
	return r.Header.Get("Server") == product
}

// Show asks the running app to come forward, and says whether there is one.
func Show(port int) bool {
	c := http.Client{Timeout: 2 * time.Second}
	r, err := c.Post(fmt.Sprintf("http://127.0.0.1:%d/show", port), "", nil)
	if err != nil {
		return false
	}
	r.Body.Close()
	return r.Header.Get("Server") == product && r.StatusCode == http.StatusNoContent
}
