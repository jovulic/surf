package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type mockProxy struct {
	addr   string
	server *http.Server

	mu     sync.Mutex
	hits   []string
	notify chan struct{}
}

func startMockProxy(addr string) (*mockProxy, error) {
	mp := &mockProxy{
		addr:   addr,
		notify: make(chan struct{}, 1),
	}
	mp.server = &http.Server{
		Addr: addr,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			dest := r.RequestURI
			if dest == "" {
				dest = r.URL.String()
			}
			mp.record(fmt.Sprintf("[%s] %s", r.Method, dest))

			w.Header().Set("Content-Type", "text/plain")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("INTERCEPTED_BY_TEST_PROXY"))
		}),
	}

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("listen on %s: %w", addr, err)
	}

	go func() {
		_ = mp.server.Serve(listener)
	}()

	return mp, nil
}

func (mp *mockProxy) record(entry string) {
	mp.mu.Lock()
	mp.hits = append(mp.hits, entry)
	mp.mu.Unlock()

	select {
	case mp.notify <- struct{}{}:
	default:
	}
}

func (mp *mockProxy) hasMatch(substr string) bool {
	mp.mu.Lock()
	defer mp.mu.Unlock()
	for _, hit := range mp.hits {
		if strings.Contains(hit, substr) {
			return true
		}
	}
	return false
}

func (mp *mockProxy) waitForMatch(ctx context.Context, substr string, timeout time.Duration) error {
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	for {
		if mp.hasMatch(substr) {
			return nil
		}
		select {
		case <-mp.notify:
		case <-timer.C:
			return fmt.Errorf("mock proxy %s did not intercept a request matching %q within %s", mp.addr, substr, timeout)
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (mp *mockProxy) shutdown() {
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := mp.server.Shutdown(shutdownCtx); err != nil {
		_ = mp.server.Close()
	}
}

func testProxyEnvFiles(ctx context.Context, name, expectedURL string) error {
	fmt.Print("Testing s6 container_environment proxy files... ")
	vars := []string{
		"HTTP_PROXY",
		"HTTPS_PROXY",
		"ALL_PROXY",
		"http_proxy",
		"https_proxy",
		"all_proxy",
	}
	for _, key := range vars {
		path := "/run/s6/container_environment/" + key
		out, err := podmanExec(ctx, name, "cat", path)
		if err != nil {
			return fmt.Errorf("read %s failed: %w (output: %s)", path, err, out)
		}
		if out != expectedURL {
			return fmt.Errorf("expected %s == %q, got %q", path, expectedURL, out)
		}
	}
	fmt.Println("OK")
	return nil
}

func runProxyTests(ctx context.Context) error {
	fmt.Println("Starting Application-Level Proxy Routing Verification...")
	fmt.Println("---------------------------------------------------------")

	// Bind on 0.0.0.0 so bridged containers can reach the host via host.containers.internal.
	defaultProxy, err := startMockProxy("0.0.0.0:48081")
	if err != nil {
		return err
	}
	defer defaultProxy.shutdown()

	overrideProxy, err := startMockProxy("0.0.0.0:48082")
	if err != nil {
		return err
	}
	defer overrideProxy.shutdown()

	fmt.Print("Testing container-wide PROXY_URL routing (no ?proxy_server=)... ")
	if err := runProxyNavigation(ctx, "test-proxy-default", "", "http://192.0.2.1", func() error {
		return defaultProxy.waitForMatch(ctx, "192.0.2.1", 15*time.Second)
	}); err != nil {
		return err
	}
	fmt.Println("OK")

	fmt.Print("Testing explicit ?proxy_server= override routing... ")
	if err := runProxyNavigation(ctx, "test-proxy-override", "http://host.containers.internal:48082", "http://192.0.2.2", func() error {
		if err := overrideProxy.waitForMatch(ctx, "192.0.2.2", 15*time.Second); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
		if defaultProxy.hasMatch("192.0.2.2") {
			return fmt.Errorf("default proxy unexpectedly received override request for 192.0.2.2")
		}
		return nil
	}); err != nil {
		return err
	}
	fmt.Println("OK")

	fmt.Println("---------------------------------------------------------")
	fmt.Println("Proxy Verification Complete. SUCCESS!")
	return nil
}

func runProxyNavigation(ctx context.Context, sessionID, proxyOverride, targetURL string, verify func() error) error {
	u, err := url.Parse(fmt.Sprintf("ws://localhost:8080/v1/browsers/%s:connect", sessionID))
	if err != nil {
		return fmt.Errorf("parse proxy ws URL: %w", err)
	}
	q := u.Query()
	q.Set("token", secret)
	if proxyOverride != "" {
		q.Set("proxy_server", proxyOverride)
	}
	u.RawQuery = q.Encode()

	conn, _, err := websocket.DefaultDialer.DialContext(ctx, u.String(), nil)
	if err != nil {
		return fmt.Errorf("proxy WebSocket dial error (%s): %w", sessionID, err)
	}
	defer func() { _ = conn.Close() }()

	navigateMsg := map[string]any{
		"id":     2,
		"method": "Target.createTarget",
		"params": map[string]any{
			"url": targetURL,
		},
	}
	if err := conn.WriteJSON(navigateMsg); err != nil {
		return fmt.Errorf("proxy WebSocket write error (%s): %w", sessionID, err)
	}

	return verify()
}
