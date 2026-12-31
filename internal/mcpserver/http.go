package mcpserver

import (
	"net"
	"net/http"
	"net/netip"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const maxHTTPSessions = 16

func limitedHTTPHandler(server *Server, options *mcp.StreamableHTTPOptions) http.Handler {
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return server.Server
	}, options)
	initialize := make(chan struct{}, 1)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.Header.Get("Mcp-Session-Id") == "" {
			select {
			case initialize <- struct{}{}:
				defer func() { <-initialize }()
			case <-r.Context().Done():
				return
			}
			count := 0
			for range server.Sessions() {
				count++
				if count >= maxHTTPSessions {
					http.Error(w, "too many MCP sessions", http.StatusTooManyRequests)
					return
				}
			}
		}
		handler.ServeHTTP(w, r)
	})
}

func NewHTTPHandler(local, nonlocal *Server) http.Handler {
	options := &mcp.StreamableHTTPOptions{
		JSONResponse:        true,
		SessionTimeout:      30 * time.Minute,
		MaxRequestBodyBytes: MaxHTTPRequestBytes,
	}
	localHandler := limitedHTTPHandler(local, options)
	nonlocalHandler := limitedHTTPHandler(nonlocal, options)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
		if address.Unmap().IsLoopback() {
			localHandler.ServeHTTP(w, r)
			return
		}
		nonlocalHandler.ServeHTTP(w, r)
	})
}
