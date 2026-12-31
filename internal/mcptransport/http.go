package mcptransport

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

type HTTPStatus struct {
	Port       int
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
	listener *dualListener
	port     int

	preferredPort int
	lan           bool
	failed        bool
}

func NewHTTPService(mcpHandler http.Handler, token *PairingToken) *HTTPService {
	admission := NewAdmission()
	return NewHTTPServiceWithAdmission(mcpHandler, token, admission)
}

func NewHTTPServiceWithAdmission(mcpHandler http.Handler, token *PairingToken, admission *Admission) *HTTPService {
	admitted := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			http.Error(w, "invalid client address", http.StatusBadRequest)
			return
		}
		address, err := netip.ParseAddr(host)
		if err != nil {
			http.Error(w, "invalid client address", http.StatusBadRequest)
			return
		}
		address = address.Unmap()
		if !address.IsLoopback() && !address.IsPrivate() && !address.IsLinkLocalUnicast() {
			http.Error(w, "only local and private network clients are supported", http.StatusForbidden)
			return
		}
		authenticate := func() bool {
			return validBearerToken(r, token.Current())
		}
		var done func()
		if r.Method == http.MethodGet {
			done, err = admission.BeginStream(r.Context(), address, authenticate)
		} else {
			done, err = admission.Begin(r.Context(), address, authenticate)
		}
		if err != nil {
			switch {
			case errors.Is(err, ErrCredential):
				writeUnauthorized(w)
			case errors.Is(err, ErrAdmissionLimit):
				http.Error(w, err.Error(), http.StatusTooManyRequests)
			case errors.Is(err, ErrAdmissionBusy):
				http.Error(w, err.Error(), http.StatusConflict)
			default:
				http.Error(w, "connection was not approved", http.StatusForbidden)
			}
			return
		}
		defer done()
		if r.Method == http.MethodGet {
			ctx, cancel := context.WithCancel(r.Context())
			defer cancel()
			untrack := admission.TrackStream(cancel)
			defer untrack()
			r = r.WithContext(ctx)
		}
		mcpHandler.ServeHTTP(w, r)
	})
	protected := RequireBearerTokenFunc(token.Current, admitted)
	crossOrigin := http.NewCrossOriginProtection()
	originChecked := crossOrigin.Handler(protected)
	return &HTTPService{handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !validEndpointHost(r) {
			http.Error(w, "invalid endpoint host", http.StatusForbidden)
			return
		}
		originChecked.ServeHTTP(w, r)
	})}
}

func validEndpointHost(r *http.Request) bool {
	local, ok := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr)
	if !ok || local == nil {
		return false
	}
	localIP, ok := netip.AddrFromSlice(local.IP)
	if !ok {
		return false
	}
	localIP = localIP.Unmap()
	if local.Zone != "" && localIP.Is6() {
		localIP = localIP.WithZone(local.Zone)
	}
	host := r.Host
	if parsedHost, port, err := net.SplitHostPort(host); err == nil {
		if port != fmt.Sprint(local.Port) {
			return false
		}
		host = parsedHost
	} else {
		host = strings.TrimPrefix(strings.TrimSuffix(host, "]"), "[")
	}
	if strings.EqualFold(host, "localhost") {
		return localIP.IsLoopback()
	}
	address, err := netip.ParseAddr(host)
	return err == nil && address.Unmap() == localIP
}

func (s *HTTPService) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener != nil {
		return errors.New("MCP HTTP listener is already running")
	}
	return s.listenPreferredLocked()
}

// SetPreferredPort sets the port Start tries first. If it is busy, Start falls back to a random port.
func (s *HTTPService) SetPreferredPort(port int) {
	s.mu.Lock()
	s.preferredPort = port
	s.mu.Unlock()
}

func (s *HTTPService) listenPreferredLocked() error {
	if s.preferredPort > 0 && s.preferredPort < 65536 {
		if err := s.listenLocked(false, s.preferredPort); err == nil {
			return nil
		}
	}
	return s.listenLocked(false, 0)
}

// SetPort moves the running listener to exactly the requested port and keeps the old one if that fails.
func (s *HTTPService) SetPort(port int) error {
	if port < 1 || port > 65535 {
		return errors.New("port must be between 1 and 65535")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener == nil {
		return errors.New("MCP HTTP listener is not running")
	}
	if s.port == port {
		s.preferredPort = port
		return nil
	}
	lan := s.lan
	listener, err := bind(lan, port)
	if err != nil {
		return fmt.Errorf("change port: %w", err)
	}
	if err := s.stopLocked(); err != nil {
		_ = listener.Close()
		return err
	}
	s.serveLocked(listener, lan)
	s.preferredPort = port
	return nil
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
	ipv4, ipv6 := s.listener.families()
	status := HTTPStatus{
		Port:       port,
		Listening:  true,
		LANEnabled: s.lan,
		Message:    "MCP listener is ready",
	}
	if s.failed || (!ipv4 && !ipv6) {
		status.Listening = false
		status.Message = "MCP listener stopped unexpectedly"
		return status
	}
	if ipv6 {
		status.LocalURL = endpoint("::1", port)
	} else {
		status.LocalURL = endpoint("127.0.0.1", port)
	}
	if !ipv4 {
		status.Message = "MCP listener is ready (IPv4 unavailable)"
	} else if !ipv6 {
		status.Message = "MCP listener is ready (IPv6 unavailable)"
	}
	if s.lan {
		status.LANURLs = lanEndpoints(port, ipv4, ipv6)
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
	listener, err := bind(lan, port)
	if err != nil {
		return err
	}
	s.serveLocked(listener, lan)
	return nil
}

func (s *HTTPService) serveLocked(listener *dualListener, lan bool) {
	server := &http.Server{
		Handler:           s.handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       5 * time.Minute,
		WriteTimeout:      5 * time.Minute,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    32 << 10,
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
	return (&url.URL{Scheme: "http", Host: net.JoinHostPort(host, fmt.Sprint(port)), Path: "/mcp"}).String()
}

func lanEndpoints(port int, allowIPv4, allowIPv6 bool) []string {
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	ipv6 := make([]string, 0)
	ipv4 := make([]string, 0)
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
			if err != nil || !prefix.Addr().IsPrivate() {
				continue
			}
			address := prefix.Addr().Unmap()
			if address.Is4() {
				if allowIPv4 {
					ipv4 = append(ipv4, endpoint(address.String(), port))
				}
			} else if allowIPv6 {
				ipv6 = append(ipv6, endpoint(address.String(), port))
			}
		}
	}
	sort.Strings(ipv6)
	sort.Strings(ipv4)
	return append(ipv6, ipv4...)
}
