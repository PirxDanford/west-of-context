package mcptransport

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"sort"
	"sync"
	"time"
)

type HTTPStatus struct {
	Listening  bool
	LANEnabled bool
	LocalURL   string
	LANURLs    []string
	Message    string
}

type HTTPService struct {
	mu       sync.Mutex
	handler  http.Handler
	server   *http.Server
	listener net.Listener
	port     int
	lan      bool
	failed   bool
}

func NewHTTPService(mcpHandler http.Handler, token *PairingToken) *HTTPService {
	protected := RequireBearerTokenFunc(token.Current, mcpHandler)
	crossOrigin := http.NewCrossOriginProtection()
	return &HTTPService{handler: crossOrigin.Handler(protected)}
}

func (s *HTTPService) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener != nil {
		return errors.New("MCP HTTP listener is already running")
	}
	return s.listenLocked(false, 0)
}

func (s *HTTPService) SetLANEnabled(enabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener == nil {
		return errors.New("MCP HTTP listener is not running")
	}
	if s.lan == enabled {
		return nil
	}
	previousLAN := s.lan
	previousPort := s.port
	if err := s.stopLocked(); err != nil {
		return err
	}
	if err := s.listenLocked(enabled, previousPort); err != nil {
		restoreErr := s.listenLocked(previousLAN, previousPort)
		if restoreErr != nil {
			return fmt.Errorf("enable LAN access failed: %v; listener recovery failed: %w", err, restoreErr)
		}
		return fmt.Errorf("change LAN access: %w", err)
	}
	return nil
}

func (s *HTTPService) Status() HTTPStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener == nil {
		return HTTPStatus{Message: "MCP listener is stopped"}
	}
	port := s.port
	status := HTTPStatus{
		Listening:  true,
		LANEnabled: s.lan,
		LocalURL:   endpoint("127.0.0.1", port),
		Message:    "MCP listener is ready",
	}
	if s.failed {
		status.Listening = false
		status.Message = "MCP listener stopped unexpectedly"
		return status
	}
	if s.lan {
		status.LANURLs = lanEndpoints(port)
	}
	return status
}

func (s *HTTPService) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener == nil {
		return nil
	}
	return s.stopLocked()
}

func (s *HTTPService) stopLocked() error {
	server := s.server
	s.server = nil
	s.listener = nil
	if server == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		_ = server.Close()
		return fmt.Errorf("stop MCP HTTP listener: %w", err)
	}
	return nil
}

func (s *HTTPService) listenLocked(lan bool, port int) error {
	address := net.JoinHostPort("127.0.0.1", fmt.Sprint(port))
	if lan {
		address = net.JoinHostPort("0.0.0.0", fmt.Sprint(port))
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return fmt.Errorf("start MCP HTTP listener: %w", err)
	}
	server := &http.Server{
		Handler:           s.handler,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	s.listener = listener
	s.server = server
	s.port = listener.Addr().(*net.TCPAddr).Port
	s.lan = lan
	s.failed = false
	go func() {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			s.mu.Lock()
			if s.server == server {
				s.failed = true
			}
			s.mu.Unlock()
		}
	}()
	return nil
}

func (s *HTTPService) ClientSetup(lan bool, token *PairingToken) (string, error) {
	status := s.Status()
	if !status.Listening {
		return "", errors.New("MCP listener is not ready")
	}
	endpoint := status.LocalURL
	if lan {
		if !status.LANEnabled || len(status.LANURLs) == 0 {
			return "", errors.New("LAN access is not available")
		}
		endpoint = status.LANURLs[0]
	}
	return ClientSetup(endpoint, token.Current())
}

func endpoint(host string, port int) string {
	return "http://" + net.JoinHostPort(host, fmt.Sprint(port)) + "/mcp"
}

func lanEndpoints(port int) []string {
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	addresses := make([]string, 0)
	for _, networkInterface := range interfaces {
		if networkInterface.Flags&net.FlagUp == 0 || networkInterface.Flags&net.FlagLoopback != 0 {
			continue
		}
		interfaceAddresses, err := networkInterface.Addrs()
		if err != nil {
			continue
		}
		for _, address := range interfaceAddresses {
			prefix, err := netip.ParsePrefix(address.String())
			if err != nil || !prefix.Addr().IsPrivate() || !prefix.Addr().Is4() {
				continue
			}
			addresses = append(addresses, endpoint(prefix.Addr().String(), port))
		}
	}
	sort.Strings(addresses)
	return addresses
}
