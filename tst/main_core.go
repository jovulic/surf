package main

import (
	"bytes"
	"fmt"
	"log"
	"net/url"
	"time"

	"github.com/gorilla/websocket"
)

func runCoreTests() {
	fmt.Println("Starting Core Stack Verification...")
	fmt.Println("------------------------------------")

	testWebSocket()
	testVNC()

	fmt.Println("------------------------------------")
	fmt.Println("Core Verification Complete. SUCCESS!")
}

func testWebSocket() {
	fmt.Print("Testing WebSocket (CDP Proxy)... ")

	u, _ := url.Parse(wsURL)
	q := u.Query()
	q.Set("token", secret)
	u.RawQuery = q.Encode()

	conn, _, err := websocket.DefaultDialer.Dial(u.String(), nil)
	if err != nil {
		log.Fatalf("\nFAILED: WebSocket dial error: %v", err)
	}
	defer func() { _ = conn.Close() }()

	// Send a basic CDP command to get browser version
	msg := map[string]any{
		"id":     1,
		"method": "Browser.getVersion",
	}
	if err := conn.WriteJSON(msg); err != nil {
		log.Fatalf("\nFAILED: WebSocket write error: %v", err)
	}

	// Wait for response
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	var resp map[string]any
	if err := conn.ReadJSON(&resp); err != nil {
		log.Fatalf("\nFAILED: WebSocket read error: %v", err)
	}

	if resp["id"].(float64) != 1 {
		log.Fatalf("\nFAILED: WebSocket response ID mismatch")
	}

	if _, ok := resp["result"]; !ok {
		log.Fatalf("\nFAILED: WebSocket response missing result: %v", resp)
	}

	fmt.Println("OK")
}

func testVNC() {
	fmt.Print("Testing VNC Proxy Tunnel... ")

	vncURL := "ws://localhost:8080/v1/browsers/test-core:vnc?token=" + secret
	conn, _, err := websocket.DefaultDialer.Dial(vncURL, nil)
	if err != nil {
		log.Fatalf("\nFAILED: VNC WebSocket dial error: %v", err)
	}
	defer func() { _ = conn.Close() }()

	// Since wayvnc sends a protocol version header immediately on connect (e.g. "RFB 003.008\n"),
	// the proxy must forward this binary message directly to the WebSocket client.
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	msgType, msg, err := conn.ReadMessage()
	if err != nil {
		log.Fatalf("\nFAILED: VNC WebSocket read error: %v", err)
	}

	if msgType != websocket.BinaryMessage {
		log.Fatalf("\nFAILED: VNC expected binary message, got %d", msgType)
	}

	if !bytes.HasPrefix(msg, []byte("RFB")) {
		log.Fatalf("\nFAILED: VNC expected RFB protocol prefix, got: %s", string(msg))
	}

	fmt.Println("OK")
}
