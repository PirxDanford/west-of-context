package localbridge

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/PirxDanford/west-of-context/internal/mcptransport"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const serviceName = "West of Context local MCP bridge"

type Store interface {
	Get(service, user string) (string, error)
	Set(service, user, secret string) error
	Delete(service, user string) error
}

type Bridge struct {
	listener  net.Listener
	directory string
	endpoint  string
	key       string
	store     Store
	admission *mcptransport.Admission
	cancel    context.CancelFunc
	mu        sync.Mutex
	sessions  map[*mcp.ServerSession]bool
	done      chan struct{}
	sessionWG sync.WaitGroup
	err       error
}

func libraryKey(root string) (string, error) {
	storyRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	gamesRoot, err := filepath.EvalSymlinks(filepath.Join(filepath.Dir(root), "games"))
	if err != nil {
		return "", err
	}
	storyRoot, err = filepath.Abs(storyRoot)
	if err != nil {
		return "", err
	}
	gamesRoot, err = filepath.Abs(gamesRoot)
	if err != nil {
		return "", err
	}
	if runtime.GOOS == "windows" {
		storyRoot = strings.ToLower(storyRoot)
		gamesRoot = strings.ToLower(gamesRoot)
	}
	sum := sha256.Sum256([]byte(storyRoot + "\x00" + gamesRoot))
	return hex.EncodeToString(sum[:]), nil
}

func Start(root string, store Store, server *mcp.Server, admission *mcptransport.Admission, maxLineLength int) (*Bridge, error) {
	key, err := libraryKey(root)
	if err != nil {
		return nil, fmt.Errorf("resolve bridge library: %w", err)
	}
	directory, err := createPrivateDirectory()
	if err != nil {
		return nil, fmt.Errorf("create private bridge directory: %w", err)
	}
	endpoint := filepath.Join(directory, "mcp")
	listener, err := net.Listen("unix", endpoint)
	if err != nil {
		_ = os.Remove(directory)
		return nil, fmt.Errorf("start local MCP bridge: %w", err)
	}
	if err := store.Set(serviceName, key, endpoint); err != nil {
		_ = listener.Close()
		_ = os.Remove(endpoint)
		_ = os.Remove(directory)
		return nil, fmt.Errorf("publish local MCP bridge in OS credential store: %w", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	bridge := &Bridge{
		listener: listener, directory: directory, endpoint: endpoint, key: key,
		store: store, admission: admission, cancel: cancel, sessions: make(map[*mcp.ServerSession]bool), done: make(chan struct{}),
	}
	server.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, request mcp.Request) (mcp.Result, error) {
			done, err := admission.Begin(ctx, netip.MustParseAddr("127.0.0.1"), nil)
			if err != nil {
				return nil, err
			}
			defer done()
			return next(ctx, method, request)
		}
	})
	go bridge.serve(ctx, server, maxLineLength)
	return bridge, nil
}

func (b *Bridge) serve(ctx context.Context, server *mcp.Server, maxLineLength int) {
	defer close(b.done)
	slots := make(chan struct{}, 4)
	for {
		conn, err := b.listener.Accept()
		if err != nil {
			if ctx.Err() == nil {
				b.mu.Lock()
				b.err = fmt.Errorf("local MCP bridge stopped: %w", err)
				b.mu.Unlock()
				fmt.Fprintln(os.Stderr, "Local MCP bridge stopped unexpectedly.")
			}
			return
		}
		select {
		case slots <- struct{}{}:
		default:
			_ = conn.Close()
			continue
		}
		session, err := server.Connect(ctx, &mcp.IOTransport{Reader: conn, Writer: conn, MaxLineLength: maxLineLength}, nil)
		if err != nil {
			_ = conn.Close()
			<-slots
			fmt.Fprintln(os.Stderr, "A local MCP bridge connection could not be established.")
			continue
		}
		b.mu.Lock()
		b.sessions[session] = true
		b.mu.Unlock()
		b.sessionWG.Add(1)
		go func() {
			defer b.sessionWG.Done()
			defer func() { <-slots }()
			_ = session.Wait()
			b.mu.Lock()
			delete(b.sessions, session)
			b.mu.Unlock()
		}()
	}
}

func (b *Bridge) Close() error {
	b.cancel()
	listenerErr := b.listener.Close()
	<-b.done
	b.admission.Shutdown()
	b.mu.Lock()
	sessions := make([]*mcp.ServerSession, 0, len(b.sessions))
	for session := range b.sessions {
		sessions = append(sessions, session)
	}
	bridgeErr := b.err
	b.mu.Unlock()
	var sessionErr error
	for _, session := range sessions {
		sessionErr = errors.Join(sessionErr, session.Close())
	}
	b.sessionWG.Wait()
	storeErr := b.store.Delete(serviceName, b.key)
	endpointErr := os.Remove(b.endpoint)
	if errors.Is(endpointErr, os.ErrNotExist) {
		endpointErr = nil
	}
	dirErr := os.Remove(b.directory)
	return errors.Join(bridgeErr, listenerErr, sessionErr, storeErr, endpointErr, dirErr)
}

func (b *Bridge) Err() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.err
}

func Proxy(ctx context.Context, root string, store Store, input io.Reader, output io.Writer) error {
	key, err := libraryKey(root)
	if err != nil {
		return fmt.Errorf("resolve bridge library: %w", err)
	}
	endpoint, err := store.Get(serviceName, key)
	if err != nil {
		return fmt.Errorf("local desktop bridge is unavailable: %w", err)
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, "unix", endpoint)
	if err != nil {
		return fmt.Errorf("connect local desktop bridge: %w", err)
	}
	defer conn.Close()
	writeDone := make(chan error, 1)
	go func() {
		_, err := io.Copy(conn, input)
		if unixConn, ok := conn.(*net.UnixConn); ok {
			err = errors.Join(err, unixConn.CloseWrite())
		}
		writeDone <- err
	}()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	_, readErr := io.Copy(output, conn)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	select {
	case writeErr := <-writeDone:
		return errors.Join(readErr, writeErr)
	default:
		return readErr
	}
}
