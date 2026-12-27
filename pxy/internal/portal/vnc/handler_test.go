package vnc

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestVNCProxyBridge(t *testing.T) {
	// 1. Start a local mock TCP server (simulating wayvnc)
	tcpListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to start mock TCP listener: %v", err)
	}
	defer tcpListener.Close()
	tcpAddr := tcpListener.Addr().String()

	tcpReceived := make(chan string, 1)
	go func() {
		conn, err := tcpListener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()

		// Read some bytes
		buf := make([]byte, 1024)
		n, err := conn.Read(buf)
		if err == nil {
			tcpReceived <- string(buf[:n])
		}

		// Write some bytes back
		_, _ = conn.Write([]byte("HELLO FROM TCP"))
	}()

	// 2. Start a mock WebSocket server that uses ProxyBridge
	upgrader := websocket.Upgrader{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wsConn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Errorf("failed to upgrade websocket: %v", err)
			return
		}
		defer wsConn.Close()

		ProxyBridge(context.Background(), wsConn, tcpAddr)
	}))
	defer s.Close()

	// Convert http URL to ws URL
	wsURL := "ws" + strings.TrimPrefix(s.URL, "http")

	// 3. Connect to the WebSocket server
	wsClient, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("failed to connect to WebSocket server: %v", err)
	}
	defer wsClient.Close()

	// Send data over WebSocket
	err = wsClient.WriteMessage(websocket.BinaryMessage, []byte("HELLO FROM WS"))
	if err != nil {
		t.Fatalf("failed to write WS message: %v", err)
	}

	// Verify TCP listener received it
	select {
	case data := <-tcpReceived:
		if data != "HELLO FROM WS" {
			t.Errorf("expected 'HELLO FROM WS', got '%s'", data)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for TCP server to receive message")
	}

	// Read data from WebSocket (the response from TCP server)
	msgType, msg, err := wsClient.ReadMessage()
	if err != nil {
		t.Fatalf("failed to read WS message: %v", err)
	}

	if msgType != websocket.BinaryMessage {
		t.Errorf("expected binary message type, got %d", msgType)
	}
	if string(msg) != "HELLO FROM TCP" {
		t.Errorf("expected 'HELLO FROM TCP', got '%s'", string(msg))
	}
}
