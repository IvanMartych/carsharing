package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"
)

func TestShutdownAllowsInFlightRequestToComplete(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	shutdownStarted := make(chan struct{})
	var releaseOnce sync.Once
	releaseRequest := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(releaseRequest)
	server := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			close(entered)
			<-release
			if _, err := io.WriteString(w, "completed"); err != nil {
				t.Errorf("write response: %v", err)
			}
		}),
		ReadHeaderTimeout: time.Second,
	}
	server.RegisterOnShutdown(func() { close(shutdownStarted) })
	cancel, stopped, client := startTestServer(t, server, time.Second)
	responseDone := make(chan error, 1)
	go func() {
		response, err := client.Get("http://carsharing.test/")
		if err != nil {
			responseDone <- err
			return
		}
		body, readErr := io.ReadAll(response.Body)
		closeErr := response.Body.Close()
		if string(body) != "completed" {
			responseDone <- errors.New("in-flight response was interrupted")
			return
		}
		responseDone <- errors.Join(readErr, closeErr)
	}()
	waitSignal(t, entered)
	cancel()
	waitSignal(t, shutdownStarted)
	select {
	case err := <-stopped:
		t.Fatalf("server stopped before the request completed: %v", err)
	default:
	}
	releaseRequest()
	if err := waitError(t, responseDone); err != nil {
		t.Fatal(err)
	}
	if err := waitError(t, stopped); err != nil {
		t.Fatal(err)
	}
}

func TestShutdownDeadlineClosesBlockedRequest(t *testing.T) {
	entered := make(chan struct{})
	requestCancelled := make(chan struct{})
	server := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			close(entered)
			<-r.Context().Done()
			close(requestCancelled)
		}),
		ReadHeaderTimeout: time.Second,
	}
	cancel, stopped, client := startTestServer(t, server, 25*time.Millisecond)
	clientDone := make(chan error, 1)
	go func() {
		response, err := client.Get("http://carsharing.test/")
		if response != nil {
			clientDone <- errors.Join(err, response.Body.Close())
			return
		}
		clientDone <- err
	}()
	waitSignal(t, entered)
	cancel()
	if err := waitError(t, stopped); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected shutdown deadline, got %v", err)
	}
	waitSignal(t, requestCancelled)
	if err := waitError(t, clientDone); err == nil {
		t.Fatal("blocked connection was not closed")
	}
}

func startTestServer(t *testing.T, server *http.Server, timeout time.Duration) (context.CancelFunc, <-chan error, *http.Client) {
	t.Helper()
	listener := &memoryListener{connections: make(chan net.Conn), closed: make(chan struct{})}
	transport := &http.Transport{DialContext: listener.dial}
	client := &http.Client{Transport: transport, Timeout: 3 * time.Second}
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan error, 1)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	go func() { stopped <- serveHTTP(ctx, server, listener, timeout, logger) }()
	t.Cleanup(func() {
		cancel()
		transport.CloseIdleConnections()
		if err := server.Close(); err != nil {
			t.Errorf("close test server: %v", err)
		}
	})
	return cancel, stopped, client
}

// HTTP проходит через настоящие net.Conn, но тест не требует системного TCP-порта.
type memoryListener struct {
	connections chan net.Conn
	closed      chan struct{}
	closeOnce   sync.Once
}

func (listener *memoryListener) Accept() (net.Conn, error) {
	select {
	case connection := <-listener.connections:
		return connection, nil
	case <-listener.closed:
		return nil, net.ErrClosed
	}
}

func (listener *memoryListener) Close() error {
	listener.closeOnce.Do(func() { close(listener.closed) })
	return nil
}

func (listener *memoryListener) Addr() net.Addr {
	return memoryAddress{}
}

func (listener *memoryListener) dial(ctx context.Context, network, address string) (net.Conn, error) {
	client, server := net.Pipe()
	select {
	case listener.connections <- server:
		return client, nil
	case <-ctx.Done():
		return nil, errors.Join(ctx.Err(), client.Close(), server.Close())
	case <-listener.closed:
		return nil, errors.Join(net.ErrClosed, client.Close(), server.Close())
	}
}

type memoryAddress struct{}

func (memoryAddress) Network() string { return "memory" }
func (memoryAddress) String() string  { return "in-memory-http" }

func waitSignal(t *testing.T, signal <-chan struct{}) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for the server")
	}
}

func waitError(t *testing.T, result <-chan error) error {
	t.Helper()
	select {
	case err := <-result:
		return err
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for a result")
		return nil
	}
}
