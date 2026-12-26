package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/gorilla/websocket"
)

func runProxyTests() {
	fmt.Println("Starting Application-Level Proxy Routing Verification...")
	fmt.Println("---------------------------------------------------------")

	hitChan := make(chan string, 10)
	// We bind to 0.0.0.0 to ensure bridged containers connecting via the host's
	// gateway interface (like host.containers.internal) can reach the server.
	proxyServer := startMockProxy("0.0.0.0:48081", hitChan)
	defer func() { _ = proxyServer.Shutdown(context.Background()) }()

	fmt.Print("Connecting to browser CDP interface... ")
	u, _ := url.Parse("ws://localhost:8080/v1/browsers/test-proxy:connect")
	q := u.Query()
	q.Set("token", secret)
	q.Set("proxy_server", "http://host.containers.internal:48081")
	u.RawQuery = q.Encode()

	conn, _, err := websocket.DefaultDialer.Dial(u.String(), nil)
	if err != nil {
		log.Fatalf("\nFAILED: WebSocket dial error: %v", err)
	}
	defer func() { _ = conn.Close() }()
	fmt.Println("Connected!")

	fmt.Print("Instructing browser to create target http://192.0.2.1... ")
	// Send CDP Target.createTarget command (Browser-level) with raw external test IP
	navigateMsg := map[string]any{
		"id":     2,
		"method": "Target.createTarget",
		"params": map[string]any{
			"url": "http://192.0.2.1",
		},
	}
	if err := conn.WriteJSON(navigateMsg); err != nil {
		log.Fatalf("\nFAILED: WebSocket write error: %v", err)
	}
	fmt.Println("Instruction sent!")

	fmt.Print("Waiting for proxy to intercept browser request... ")
	select {
	case interceptedURL := <-hitChan:
		fmt.Printf("\nSUCCESS: Proxy intercepted request to: %s\n", interceptedURL)
		fmt.Println("---------------------------------------------------------")
		fmt.Println("Proxy Verification Complete. SUCCESS!")
	case <-time.After(15 * time.Second):
		log.Fatalf("\nFAILED: Proxy did not intercept any browser requests within 15 seconds! Application-level proxy routing is failing.")
	}
}

func startMockProxy(addr string, hitChan chan string) *http.Server {
	server := &http.Server{
		Addr: addr,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Record the destination host or path
			dest := r.RequestURI
			if dest == "" {
				dest = r.URL.String()
			}
			hitChan <- fmt.Sprintf("[%s] %s", r.Method, dest)

			// Respond with a simple proxy confirmation page
			w.Header().Set("Content-Type", "text/plain")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("INTERCEPTED_BY_TEST_PROXY"))
		}),
	}

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatalf("Failed to listen on %s: %v", addr, err)
	}

	go func() {
		_ = server.Serve(listener)
	}()

	return server
}
