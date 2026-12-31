package mcptransport

import (
	"errors"
	"fmt"
	"net"
	"sync"
)

type acceptResult struct {
	conn net.Conn
	err  error
}

type dualListener struct {
	listeners []net.Listener
	results   chan acceptResult
	closed    chan struct{}
	once      sync.Once
	closeErr  error
	mu        sync.Mutex
	ipv4      bool
	ipv6      bool
	acceptErr error
}

func bind(lan bool, port int) (*dualListener, error) {
	return bindWith(lan, port, net.Listen)
}

func bindWith(lan bool, port int, listen func(string, string) (net.Listener, error)) (*dualListener, error) {
	ipv4, ipv6 := "127.0.0.1", "::1"
	if lan {
		ipv4, ipv6 = "0.0.0.0", "::"
	}
	listener := &dualListener{
		results: make(chan acceptResult),
		closed:  make(chan struct{}),
	}
	var bindErr error
	for _, family := range []struct {
		network string
		host    string
	}{
		{"tcp6", ipv6},
		{"tcp4", ipv4},
	} {
		underlying, err := listen(family.network, net.JoinHostPort(family.host, fmt.Sprint(port)))
		if err != nil {
			bindErr = errors.Join(bindErr, fmt.Errorf("start %s MCP listener: %w", family.network, err))
			continue
		}
		if port == 0 {
			port = underlying.Addr().(*net.TCPAddr).Port
		}
		listener.listeners = append(listener.listeners, underlying)
		if family.network == "tcp6" {
			listener.ipv6 = true
		} else {
			listener.ipv4 = true
		}
	}
	if len(listener.listeners) == 0 {
		return nil, bindErr
	}
	for _, underlying := range listener.listeners {
		go listener.accept(underlying, underlying.Addr().(*net.TCPAddr).IP.To4() == nil)
	}
	return listener, nil
}

func (l *dualListener) accept(underlying net.Listener, ipv6 bool) {
	for {
		conn, err := underlying.Accept()
		if err != nil {
			select {
			case <-l.closed:
				return
			default:
			}
			if closeErr := underlying.Close(); closeErr != nil && !errors.Is(closeErr, net.ErrClosed) {
				err = errors.Join(err, closeErr)
			}
			l.mu.Lock()
			if ipv6 {
				l.ipv6 = false
			} else {
				l.ipv4 = false
			}
			l.acceptErr = errors.Join(l.acceptErr, err)
			last := !l.ipv4 && !l.ipv6
			err = l.acceptErr
			l.mu.Unlock()
			if last {
				select {
				case l.results <- acceptResult{err: err}:
				case <-l.closed:
				}
			}
			return
		}
		select {
		case l.results <- acceptResult{conn: conn, err: err}:
		case <-l.closed:
			if conn != nil {
				_ = conn.Close()
			}
			return
		}
	}
}

func (l *dualListener) families() (ipv4, ipv6 bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.ipv4, l.ipv6
}

func (l *dualListener) Accept() (net.Conn, error) {
	select {
	case result := <-l.results:
		return result.conn, result.err
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *dualListener) Close() error {
	l.once.Do(func() {
		close(l.closed)
		for _, listener := range l.listeners {
			if err := listener.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
				l.closeErr = errors.Join(l.closeErr, err)
			}
		}
	})
	return l.closeErr
}

func (l *dualListener) Addr() net.Addr {
	return l.listeners[0].Addr()
}
