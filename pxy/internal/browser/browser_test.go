package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestParseBrowserType(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected BrowserType
	}{
		{"chrome lowercase", "chrome", BrowserCHROME},
		{"chrome uppercase", "CHROME", BrowserCHROME},
		{"chrome mixed", "ChRoMe", BrowserCHROME},
		{"empty string", "", BrowserUNSPECIFIED},
		{"unknown string", "unknown", BrowserUNSPECIFIED},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ParseBrowserType(tt.input)
			if result != tt.expected {
				t.Errorf("ParseBrowser(%q) = %v, want %v", tt.input, result, tt.expected)
			}
		})
	}
}

func TestHandleClientMessage_BrowserClose(t *testing.T) {
	b := &Browser{browserType: BrowserCHROME}
	req := map[string]any{"id": 1, "method": "Browser.close"}
	msg, _ := json.Marshal(req)

	resp, forward := b.handleClientMessage(msg)
	if forward {
		t.Error("expected forward to be false")
	}
	if resp == nil {
		t.Fatal("expected non-nil response")
	}

	var res map[string]any
	if err := json.Unmarshal(resp, &res); err != nil {
		t.Fatal(err)
	}
	if res["id"].(float64) != 1 {
		t.Errorf("expected id 1, got %v", res["id"])
	}
}

func TestBrowser_Endpoint(t *testing.T) {
	t.Run("reads browser-level URL from /json/version", func(t *testing.T) {
		var srvURL string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/json/version":
				_, _ = fmt.Fprintf(w, `{"webSocketDebuggerUrl":"ws://127.0.0.1:12345/devtools/browser/abc"}`)
			case "/json/list":
				_, _ = fmt.Fprintf(w, `[{"type":"page","webSocketDebuggerUrl":"ws://127.0.0.1:12345/devtools/page/1"}]`)
			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()
		srvURL = srv.URL
		u, err := url.Parse(srvURL)
		if err != nil {
			t.Fatalf("parse server url: %v", err)
		}
		port, err := strconv.Atoi(u.Port())
		if err != nil {
			t.Fatalf("parse server port: %v", err)
		}

		b := &Browser{browserType: BrowserCHROME, port: port}
		got := b.Endpoint()
		want := "ws://127.0.0.1:12345/devtools/browser/abc"
		if got != want {
			t.Errorf("Endpoint() = %q, want %q", got, want)
		}
	})

	t.Run("chrome fallback", func(t *testing.T) {
		b := &Browser{browserType: BrowserCHROME, port: 9222}
		endpoint := b.Endpoint()
		expected := "ws://127.0.0.1:9222"
		if endpoint != expected {
			t.Errorf("expected %q, got %q", expected, endpoint)
		}
	})

	t.Run("non-200 and empty webSocketDebuggerUrl fall back", func(t *testing.T) {
		cases := []struct {
			name   string
			status int
			body   string
		}{
			{"non-200 status", http.StatusServiceUnavailable, `{}`},
			{"empty debugger url", http.StatusOK, `{"webSocketDebuggerUrl":""}`},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(tc.status)
					_, _ = w.Write([]byte(tc.body))
				}))
				defer srv.Close()
				u, err := url.Parse(srv.URL)
				if err != nil {
					t.Fatalf("parse url: %v", err)
				}
				port, err := strconv.Atoi(u.Port())
				if err != nil {
					t.Fatalf("parse port: %v", err)
				}
				b := &Browser{browserType: BrowserCHROME, port: port}
				want := fmt.Sprintf("ws://127.0.0.1:%d", port)
				if got := b.Endpoint(); got != want {
					t.Errorf("Endpoint() = %q, want %q", got, want)
				}
			})
		}
	})

	t.Run("unspecified panics", func(t *testing.T) {
		defer func() {
			if r := recover(); r == nil {
				t.Error("expected Endpoint to panic on unspecified browser type")
			}
		}()
		b := &Browser{browserType: BrowserUNSPECIFIED, port: 9222}
		_ = b.Endpoint()
	})

	t.Run("unsupported panics", func(t *testing.T) {
		defer func() {
			if r := recover(); r == nil {
				t.Error("expected Endpoint to panic on unsupported browser type")
			}
		}()
		b := &Browser{browserType: BrowserType(999), port: 9222}
		_ = b.Endpoint()
	})
}

func TestBrowserHelperProcess(t *testing.T) {
	mode := os.Getenv("SURF_BROWSER_HELPER_MODE")
	if mode == "" {
		return
	}
	var args []string
	for i, a := range os.Args {
		if a == "--" {
			args = os.Args[i+1:]
			break
		}
	}
	var port string
	for _, a := range args {
		if p, ok := strings.CutPrefix(a, "--remote-debugging-port="); ok {
			port = p
		}
	}
	if mode == "exit" {
		os.Exit(7)
	}
	if mode == "stall" {
		if flagFile := os.Getenv("SURF_BROWSER_HELPER_STARTED"); flagFile != "" {
			_ = os.WriteFile(flagFile, []byte("started"), 0o600)
		}
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)
		<-sigCh
		return
	}
	if mode == "slow" {
		time.Sleep(500 * time.Millisecond)
	}
	if mode == "ignore_term" {
		signal.Ignore(syscall.SIGTERM)
	}
	if flagFile := os.Getenv("SURF_BROWSER_HELPER_STARTED"); flagFile != "" {
		_ = os.WriteFile(flagFile, []byte("started"), 0o600)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/json/version", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"webSocketDebuggerUrl":"ws://127.0.0.1:%s/devtools/browser/1"}`, port)
	})
	srv := &http.Server{Addr: "127.0.0.1:" + port, Handler: mux}
	go func() { _ = srv.ListenAndServe() }()

	if mode == "ignore_term" {
		time.Sleep(10 * time.Second)
		return
	}
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)
	<-sigCh
	_ = srv.Close()
}

func installBrowserShim(t *testing.T, mode string) string {
	t.Helper()
	dir := t.TempDir()
	startedFile := filepath.Join(dir, "started")
	shimPath := filepath.Join(dir, "chromium")
	testBin := strings.ReplaceAll(os.Args[0], "'", "'\\''")
	script := fmt.Sprintf("#!/bin/sh\nexec '%s' -test.run='^TestBrowserHelperProcess$' -- \"$@\"\n", testBin)
	if err := os.WriteFile(shimPath, []byte(script), 0o755); err != nil {
		t.Fatalf("write shim: %v", err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("SURF_BROWSER_HELPER_MODE", mode)
	t.Setenv("SURF_BROWSER_HELPER_STARTED", startedFile)
	return startedFile
}

func TestBrowser_StartAbortsOnEarlyExitAndShutdownReapsSigkill(t *testing.T) {
	t.Run("early exit fails immediately instead of waiting 15s", func(t *testing.T) {
		installBrowserShim(t, "exit")
		port, err := findFreePort()
		if err != nil {
			t.Fatalf("free port: %v", err)
		}
		cfg, err := DefaultConfig(BrowserCHROME, port)
		if err != nil {
			t.Fatalf("default config: %v", err)
		}
		b, err := NewBrowser(cfg)
		if err != nil {
			t.Fatalf("new browser: %v", err)
		}
		start := time.Now()
		if err := b.Start(context.Background()); err == nil {
			b.Shutdown(context.Background())
			t.Fatal("expected Start to fail on early child exit")
		}
		if elapsed := time.Since(start); elapsed > 3*time.Second {
			t.Errorf("Start took %v to detect early exit, want < 3s", elapsed)
		}
	})

	t.Run("Shutdown reaps process ignoring SIGTERM via SIGKILL", func(t *testing.T) {
		installBrowserShim(t, "ignore_term")
		port, err := findFreePort()
		if err != nil {
			t.Fatalf("free port: %v", err)
		}
		cfg, err := DefaultConfig(BrowserCHROME, port)
		if err != nil {
			t.Fatalf("default config: %v", err)
		}
		b, err := NewBrowser(cfg)
		if err != nil {
			t.Fatalf("new browser: %v", err)
		}
		if err := b.Start(context.Background()); err != nil {
			t.Fatalf("Start failed: %v", err)
		}
		b.Shutdown(context.Background())
		select {
		case _, ok := <-b.exitCh:
			if ok {
				// Buffer had exit err; channel should close promptly after Wait returns.
				<-b.exitCh
			}
		default:
			t.Error("expected exitCh to be closed (process reaped) when Shutdown returned")
		}
	})
}
