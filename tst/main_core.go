package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

func runCoreTests(ctx context.Context) error {
	fmt.Println("Starting Core Stack Verification...")
	fmt.Println("------------------------------------")

	if err := testHealthAndAuth(ctx); err != nil {
		return err
	}
	if err := testWebSocket(ctx); err != nil {
		return err
	}
	if err := testVNC(ctx); err != nil {
		return err
	}
	if err := testNoVNCSmoke(ctx); err != nil {
		return err
	}

	fmt.Println("------------------------------------")
	fmt.Println("Core Verification Complete. SUCCESS!")
	return nil
}

func testHealthAndAuth(ctx context.Context) error {
	fmt.Print("Testing /health and SURF_SECRET auth enforcement... ")
	client := &http.Client{Timeout: 5 * time.Second}

	checks := []struct {
		name   string
		path   string
		bearer string
		want   int
	}{
		{"unauthenticated /health", "/health", "", http.StatusOK},
		{"unauthenticated /v1/browsers", "/v1/browsers", "", http.StatusUnauthorized},
		{"invalid bearer /v1/browsers", "/v1/browsers", "wrong_secret", http.StatusUnauthorized},
		{"valid bearer /v1/browsers", "/v1/browsers", secret, http.StatusOK},
	}

	for _, tc := range checks {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+tc.path, nil)
		if err != nil {
			return fmt.Errorf("%s: build request: %w", tc.name, err)
		}
		if tc.bearer != "" {
			req.Header.Set("Authorization", "Bearer "+tc.bearer)
		}
		resp, err := client.Do(req)
		if err != nil {
			return fmt.Errorf("%s: request failed: %w", tc.name, err)
		}
		status := resp.StatusCode
		_ = resp.Body.Close()
		if status != tc.want {
			return fmt.Errorf("%s: got HTTP %d, want %d", tc.name, status, tc.want)
		}
	}

	conn, resp, err := websocket.DefaultDialer.DialContext(ctx, wsURL, nil)
	if err == nil {
		_ = conn.Close()
		return fmt.Errorf("unauthenticated :connect unexpectedly succeeded")
	}
	if resp == nil || resp.StatusCode != http.StatusUnauthorized {
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		return fmt.Errorf("unauthenticated :connect got HTTP %d (err: %v), want 401", status, err)
	}

	fmt.Println("OK")
	return nil
}

func testWebSocket(ctx context.Context) error {
	fmt.Print("Testing WebSocket (CDP Proxy)... ")

	u, err := url.Parse(wsURL)
	if err != nil {
		return fmt.Errorf("parse wsURL: %w", err)
	}
	q := u.Query()
	q.Set("token", secret)
	u.RawQuery = q.Encode()

	conn, _, err := websocket.DefaultDialer.DialContext(ctx, u.String(), nil)
	if err != nil {
		return fmt.Errorf("WebSocket dial error: %w", err)
	}
	defer func() { _ = conn.Close() }()

	msg := map[string]any{
		"id":     1,
		"method": "Browser.getVersion",
	}
	if err := conn.WriteJSON(msg); err != nil {
		return fmt.Errorf("WebSocket write error: %w", err)
	}

	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	var resp map[string]any
	if err := conn.ReadJSON(&resp); err != nil {
		return fmt.Errorf("WebSocket read error: %w", err)
	}

	id, ok := resp["id"].(float64)
	if !ok || id != 1 {
		return fmt.Errorf("WebSocket response ID mismatch: %v", resp["id"])
	}
	if _, ok := resp["result"]; !ok {
		return fmt.Errorf("WebSocket response missing result: %v", resp)
	}

	fmt.Println("OK")
	return nil
}

func testVNC(ctx context.Context) error {
	fmt.Print("Testing VNC Proxy Tunnel... ")

	vncURL := "ws://localhost:8080/v1/browsers/test-core:vnc?token=" + url.QueryEscape(secret)
	conn, _, err := websocket.DefaultDialer.DialContext(ctx, vncURL, nil)
	if err != nil {
		return fmt.Errorf("VNC WebSocket dial error: %w", err)
	}
	defer func() { _ = conn.Close() }()

	// wayvnc sends its protocol version header immediately on connect (for example "RFB 003.008\n").
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	msgType, msg, err := conn.ReadMessage()
	if err != nil {
		return fmt.Errorf("VNC WebSocket read error: %w", err)
	}
	if msgType != websocket.BinaryMessage {
		return fmt.Errorf("VNC expected binary message, got %d", msgType)
	}
	if !bytes.HasPrefix(msg, []byte("RFB")) {
		return fmt.Errorf("VNC expected RFB protocol prefix, got: %s", string(msg))
	}

	fmt.Println("OK")
	return nil
}

type cdpSmokeClient struct {
	conn           *websocket.Conn
	nextID         int
	httpErrors     []string
	loadFailures   []string
	consoleErrors  []string
	exceptionTexts []string
}

type cdpMessage struct {
	ID     int             `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func (c *cdpSmokeClient) recordEvent(msg cdpMessage) {
	switch msg.Method {
	case "Network.responseReceived":
		var payload struct {
			Response struct {
				URL    string `json:"url"`
				Status int    `json:"status"`
			} `json:"response"`
		}
		if json.Unmarshal(msg.Params, &payload) == nil && payload.Response.Status >= 400 {
			c.httpErrors = append(c.httpErrors, fmt.Sprintf("%d %s", payload.Response.Status, payload.Response.URL))
		}
	case "Network.loadingFailed":
		var payload struct {
			ErrorText string `json:"errorText"`
			Canceled  bool   `json:"canceled"`
		}
		if json.Unmarshal(msg.Params, &payload) == nil && !payload.Canceled {
			c.loadFailures = append(c.loadFailures, payload.ErrorText)
		}
	case "Runtime.exceptionThrown":
		var payload struct {
			ExceptionDetails struct {
				Text string `json:"text"`
			} `json:"exceptionDetails"`
		}
		if json.Unmarshal(msg.Params, &payload) == nil {
			c.exceptionTexts = append(c.exceptionTexts, payload.ExceptionDetails.Text)
		}
	case "Runtime.consoleAPICalled":
		var payload struct {
			Type string `json:"type"`
			Args []struct {
				Value       any    `json:"value"`
				Description string `json:"description"`
			} `json:"args"`
		}
		if json.Unmarshal(msg.Params, &payload) == nil && payload.Type == "error" {
			parts := make([]string, 0, len(payload.Args))
			for _, arg := range payload.Args {
				if arg.Description != "" {
					parts = append(parts, arg.Description)
				} else if arg.Value != nil {
					parts = append(parts, fmt.Sprint(arg.Value))
				}
			}
			c.consoleErrors = append(c.consoleErrors, strings.Join(parts, " "))
		}
	case "Log.entryAdded":
		var payload struct {
			Entry struct {
				Level string `json:"level"`
				Text  string `json:"text"`
			} `json:"entry"`
		}
		if json.Unmarshal(msg.Params, &payload) == nil && payload.Entry.Level == "error" {
			c.consoleErrors = append(c.consoleErrors, fmt.Sprintf("[log] %s", payload.Entry.Text))
		}
	}
}

func (c *cdpSmokeClient) call(sessionID, method string, params any) (json.RawMessage, error) {
	c.nextID++
	id := c.nextID

	req := map[string]any{
		"id":     id,
		"method": method,
	}
	if sessionID != "" {
		req["sessionId"] = sessionID
	}
	if params != nil {
		req["params"] = params
	}
	if err := c.conn.WriteJSON(req); err != nil {
		return nil, fmt.Errorf("CDP write %s: %w", method, err)
	}

	_ = c.conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	for {
		var msg cdpMessage
		if err := c.conn.ReadJSON(&msg); err != nil {
			return nil, fmt.Errorf("CDP read %s: %w", method, err)
		}
		if msg.ID == 0 {
			c.recordEvent(msg)
			continue
		}
		if msg.ID != id {
			continue
		}
		if msg.Error != nil {
			return nil, fmt.Errorf("CDP %s error (%d): %s", method, msg.Error.Code, msg.Error.Message)
		}
		return msg.Result, nil
	}
}

func testNoVNCSmoke(ctx context.Context) error {
	fmt.Print("Testing headless browser noVNC smoke check... ")

	smokeURL := fmt.Sprintf("ws://localhost:8080/v1/browsers/test-novnc-smoke:connect?token=%s&headless=true", url.QueryEscape(secret))
	conn, _, err := websocket.DefaultDialer.DialContext(ctx, smokeURL, nil)
	if err != nil {
		return fmt.Errorf("noVNC smoke CDP dial error: %w", err)
	}
	defer func() { _ = conn.Close() }()

	client := &cdpSmokeClient{conn: conn}

	rawTarget, err := client.call("", "Target.createTarget", map[string]any{"url": "about:blank"})
	if err != nil {
		return err
	}
	var targetRes struct {
		TargetID string `json:"targetId"`
	}
	if err := json.Unmarshal(rawTarget, &targetRes); err != nil || targetRes.TargetID == "" {
		return fmt.Errorf("unexpected Target.createTarget result: %s (err: %v)", string(rawTarget), err)
	}

	rawAttach, err := client.call("", "Target.attachToTarget", map[string]any{
		"targetId": targetRes.TargetID,
		"flatten":  true,
	})
	if err != nil {
		return err
	}
	var attachRes struct {
		SessionID string `json:"sessionId"`
	}
	if err := json.Unmarshal(rawAttach, &attachRes); err != nil || attachRes.SessionID == "" {
		return fmt.Errorf("unexpected Target.attachToTarget result: %s (err: %v)", string(rawAttach), err)
	}
	sessionID := attachRes.SessionID

	for _, domain := range []string{"Network.enable", "Runtime.enable", "Page.enable", "Log.enable"} {
		if _, err := client.call(sessionID, domain, nil); err != nil {
			return err
		}
	}

	if _, err := client.call(sessionID, "Network.setCookie", map[string]any{
		"name":  "surf_token",
		"value": secret,
		"url":   baseURL,
	}); err != nil {
		return err
	}

	if _, err := client.call(sessionID, "Page.navigate", map[string]any{
		"url": baseURL + "/vnc?id=test-core",
	}); err != nil {
		return err
	}

	const probeExpr = `(() => {
		const canvas = document.querySelector("#vnc-target canvas");
		const logEl = document.getElementById("log");
		return {
			hasRFB: typeof window.RFB === "function",
			logText: logEl ? (logEl.textContent || "") : "",
			canvasW: canvas ? canvas.width : 0,
			canvasH: canvas ? canvas.height : 0
		};
	})()`

	type probeState struct {
		HasRFB  bool   `json:"hasRFB"`
		LogText string `json:"logText"`
		CanvasW int    `json:"canvasW"`
		CanvasH int    `json:"canvasH"`
	}

	deadline := time.Now().Add(15 * time.Second)
	var last probeState
	for {
		rawEval, err := client.call(sessionID, "Runtime.evaluate", map[string]any{
			"expression":    probeExpr,
			"returnByValue": true,
		})
		if err != nil {
			return err
		}
		var evalRes struct {
			Result struct {
				Value probeState `json:"value"`
			} `json:"result"`
		}
		if err := json.Unmarshal(rawEval, &evalRes); err != nil {
			return fmt.Errorf("decode noVNC probe result: %w", err)
		}
		last = evalRes.Result.Value

		if last.HasRFB && strings.Contains(last.LogText, "connected successfully") && last.CanvasW > 0 && last.CanvasH > 0 {
			break
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("noVNC smoke check timed out; last state=%+v httpErrors=%v loadFailures=%v consoleErrors=%v exceptions=%v",
				last, client.httpErrors, client.loadFailures, client.consoleErrors, client.exceptionTexts)
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}

	if len(client.httpErrors) > 0 || len(client.loadFailures) > 0 || len(client.consoleErrors) > 0 || len(client.exceptionTexts) > 0 {
		return fmt.Errorf("noVNC smoke check observed errors: httpErrors=%v loadFailures=%v consoleErrors=%v exceptions=%v",
			client.httpErrors, client.loadFailures, client.consoleErrors, client.exceptionTexts)
	}

	fmt.Println("OK")
	return nil
}
