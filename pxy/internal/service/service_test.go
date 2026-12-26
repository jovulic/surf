package service_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/jovulic/surf/pxy/internal/browser"
	"github.com/jovulic/surf/pxy/internal/config"
	"github.com/jovulic/surf/pxy/internal/portal"
	"github.com/jovulic/surf/pxy/internal/portal/templates"
	"github.com/jovulic/surf/pxy/internal/service"
	slogctx "github.com/veqryn/slog-context"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	os.Exit(m.Run())
}

// TestFakeChromiumHelper acts as a fake chromium binary when invoked via the shim script.
func TestFakeChromiumHelper(t *testing.T) {
	argvFile := os.Getenv("SURF_FAKE_CHROMIUM_ARGV")
	if argvFile == "" {
		return
	}

	var args []string
	for i, arg := range os.Args {
		if arg == "--" {
			args = os.Args[i+1:]
			break
		}
	}

	var port string
	for _, arg := range args {
		if p, ok := strings.CutPrefix(arg, "--remote-debugging-port="); ok {
			port = p
		}
	}

	encoded, err := json.Marshal(args)
	if err != nil {
		os.Exit(2)
	}
	if err := os.WriteFile(argvFile, encoded, 0o600); err != nil {
		os.Exit(3)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:"+port)
	if err != nil {
		os.Exit(4)
	}
	defer func() { _ = ln.Close() }()

	upgrader := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/json/version", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"webSocketDebuggerUrl":"ws://127.0.0.1:%s/devtools/browser/1"}`, port)
	})
	mux.HandleFunc("/json/list", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `[{"type":"page","webSocketDebuggerUrl":"ws://127.0.0.1:%s/devtools/page/1"}]`, port)
	})
	wsHandler := func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}
	mux.HandleFunc("/devtools/browser/1", wsHandler)
	mux.HandleFunc("/devtools/page/1", wsHandler)

	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(ln) }()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)
	<-sigCh
	_ = srv.Close()
}

func installFakeChromium(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	argvFile := filepath.Join(dir, "argv.json")
	shimPath := filepath.Join(dir, "chromium")
	testBin := strings.ReplaceAll(os.Args[0], "'", "'\\''")
	script := fmt.Sprintf("#!/bin/sh\nexec '%s' -test.run='^TestFakeChromiumHelper$' -- \"$@\"\n", testBin)
	if err := os.WriteFile(shimPath, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake chromium shim: %v", err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("SURF_FAKE_CHROMIUM_ARGV", argvFile)
	return argvFile
}

func readFakeArgv(t *testing.T, argvFile string) []string {
	t.Helper()
	data, err := os.ReadFile(argvFile)
	if err != nil {
		t.Fatalf("read fake chromium argv: %v", err)
	}
	var args []string
	if err := json.Unmarshal(data, &args); err != nil {
		t.Fatalf("decode fake chromium argv: %v", err)
	}
	return args
}

func TestHealth(t *testing.T) {
	pm := browser.NewBrowserManager(t.TempDir())
	s := service.NewService(pm, nil, config.Config{})
	router := gin.New()
	router.GET("/health", s.Health)

	req, _ := http.NewRequest(http.MethodGet, "/health", nil)
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)

	if status := rr.Code; status != http.StatusOK {
		t.Errorf("handler returned wrong status code: got %v want %v", status, http.StatusOK)
	}
}

func TestAuthMiddleware(t *testing.T) {
	secret := "test-secret"
	router := gin.New()
	router.Use(service.AuthMiddleware(secret))
	router.GET("/protected", func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	})

	// 1. Authorized via query param
	req, _ := http.NewRequest(http.MethodGet, "/protected?token=test-secret", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Errorf("expected 200 with query token, got %d", rr.Code)
	}

	// 2. Authorized via Bearer header
	req, _ = http.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer test-secret")
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Errorf("expected 200 with bearer token, got %d", rr.Code)
	}

	// 3. Authorized via Cookie
	req, _ = http.NewRequest(http.MethodGet, "/protected", nil)
	req.AddCookie(&http.Cookie{Name: "surf_token", Value: "test-secret"})
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Errorf("expected 200 with cookie, got %d", rr.Code)
	}

	// 4. Unauthorized API request (JSON 401)
	req, _ = http.NewRequest(http.MethodGet, "/protected", nil)
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 for unauthorized API request, got %d", rr.Code)
	}

	// 5. Unauthorized Browser request with Accept: text/html (Redirect to /login)
	req, _ = http.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusFound {
		t.Errorf("expected 302 redirect for browser HTML request, got %d", rr.Code)
	}
	if loc := rr.Header().Get("Location"); loc != "/login" {
		t.Errorf("expected Location /login, got %s", loc)
	}
}

func TestLoginFlow(t *testing.T) {
	var conf config.Config
	conf.Service.Secret = "my-secret-key"
	bm := browser.NewBrowserManager(t.TempDir())
	port := portal.NewPortal(conf)
	svc := service.NewService(bm, port, conf)

	router := gin.New()
	service.RegisterRoutes(router, svc, conf)

	// 1. GET /login should render the login HTML page
	req, _ := http.NewRequest(http.MethodGet, "/login", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Errorf("expected 200 for GET /login, got %d", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "Surf") {
		t.Errorf("expected login page to contain 'Surf'")
	}

	// 2. POST /login with invalid token
	formData := url.Values{}
	formData.Set("token", "wrong-secret")
	req, _ = http.NewRequest(http.MethodPost, "/login", strings.NewReader(formData.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 for wrong token, got %d", rr.Code)
	}

	// 3. POST /login with valid token sets cookie with HttpOnly and SameSite=Lax and redirects
	formData.Set("token", "my-secret-key")
	req, _ = http.NewRequest(http.MethodPost, "/login", strings.NewReader(formData.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusSeeOther {
		t.Errorf("expected 303 for successful login, got %d", rr.Code)
	}
	cookies := rr.Result().Cookies()
	var authCookie *http.Cookie
	for _, c := range cookies {
		if c.Name == "surf_token" {
			authCookie = c
			break
		}
	}
	if authCookie == nil || authCookie.Value != "my-secret-key" {
		t.Fatalf("expected surf_token cookie to be set with 'my-secret-key'")
	}
	if !authCookie.HttpOnly {
		t.Error("expected login cookie to have HttpOnly")
	}
	if authCookie.SameSite != http.SameSiteLaxMode {
		t.Errorf("expected login cookie SameSite=Lax, got %v", authCookie.SameSite)
	}
	if authCookie.MaxAge != 3600*24*7 {
		t.Errorf("expected login cookie MaxAge=%d, got %d", 3600*24*7, authCookie.MaxAge)
	}

	// 3b. GET /login with matching cookie redirects to /, mismatched cookie renders login page.
	req, _ = http.NewRequest(http.MethodGet, "/login", nil)
	req.AddCookie(authCookie)
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusSeeOther || rr.Header().Get("Location") != "/" {
		t.Errorf("expected authenticated GET /login to redirect 303 to /, got %d %q", rr.Code, rr.Header().Get("Location"))
	}
	req, _ = http.NewRequest(http.MethodGet, "/login", nil)
	req.AddCookie(&http.Cookie{Name: "surf_token", Value: "wrong-secret"})
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Errorf("expected mismatched cookie GET /login to return 200, got %d", rr.Code)
	}

	// 4. GET / with auth cookie renders dashboard
	req, _ = http.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(authCookie)
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Errorf("expected 200 for authenticated dashboard, got %d", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "Surf") {
		t.Errorf("expected dashboard to contain 'Surf'")
	}

	// 5. GET /logout clears cookie with HttpOnly and SameSite=Lax and redirects to /login
	req, _ = http.NewRequest(http.MethodGet, "/logout", nil)
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusSeeOther {
		t.Errorf("expected 303 for logout, got %d", rr.Code)
	}
	if loc := rr.Header().Get("Location"); loc != "/login" {
		t.Errorf("expected Location /login after logout, got %s", loc)
	}
	var logoutCookie *http.Cookie
	for _, c := range rr.Result().Cookies() {
		if c.Name == "surf_token" {
			logoutCookie = c
			break
		}
	}
	if logoutCookie == nil {
		t.Fatal("expected logout response to emit surf_token clearing cookie")
	}
	if !logoutCookie.HttpOnly || logoutCookie.SameSite != http.SameSiteLaxMode || logoutCookie.MaxAge >= 0 {
		t.Errorf("unexpected logout cookie attributes: HttpOnly=%v SameSite=%v MaxAge=%d", logoutCookie.HttpOnly, logoutCookie.SameSite, logoutCookie.MaxAge)
	}
}

func TestDashboardAndTerminate(t *testing.T) {
	conf := config.Config{}
	bm := browser.NewBrowserManager(t.TempDir())
	port := portal.NewPortal(conf)
	svc := service.NewService(bm, port, conf)

	router := gin.New()
	service.RegisterRoutes(router, svc, conf)

	// GET /portal/sessions returns HTML partial
	req, _ := http.NewRequest(http.MethodGet, "/portal/sessions", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Errorf("expected 200 for /portal/sessions, got %d", rr.Code)
	}

	// POST /portal/terminate terminates profile
	req, _ = http.NewRequest(http.MethodPost, "/portal/terminate?id=nonexistent", nil)
	req.Header.Set("HX-Request", "true")
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Errorf("expected 200 for terminate HTMX, got %d", rr.Code)
	}

	// POST /portal/launch launches and returns sessions partial
	launchData := url.Values{}
	launchData.Set("session_id", "test-svc-launch")
	launchData.Set("profile_id", "test-durable-prof")
	launchData.Set("headless", "true")
	req, _ = http.NewRequest(http.MethodPost, "/portal/launch", strings.NewReader(launchData.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Errorf("expected 200 for /portal/launch, got %d", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "test-svc-launch") {
		t.Errorf("expected session list to contain 'test-svc-launch'")
	}
	launchID := rr.Header().Get("X-Session-ID")
	defer func() { _ = bm.Terminate(context.Background(), launchID) }()

	// POST /portal/launch with empty session_id auto-generates one
	emptyData := url.Values{}
	emptyData.Set("headless", "true")
	req, _ = http.NewRequest(http.MethodPost, "/portal/launch", strings.NewReader(emptyData.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Errorf("expected 200 for empty launch, got %d", rr.Code)
	}
	generatedID := rr.Header().Get("X-Session-ID")
	if !strings.HasPrefix(generatedID, "session-") {
		t.Errorf("expected generated session ID starting with 'session-', got %s", generatedID)
	}
	defer func() { _ = bm.Terminate(context.Background(), generatedID) }()
}

func TestStaticAssets(t *testing.T) {
	conf := config.Config{}
	bm := browser.NewBrowserManager(t.TempDir())
	port := portal.NewPortal(conf)
	svc := service.NewService(bm, port, conf)

	router := gin.New()
	service.RegisterRoutes(router, svc, conf)

	// Verify cockpit.css
	req, _ := http.NewRequest(http.MethodGet, "/portal/static/cockpit.css", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Errorf("expected 200 for /portal/static/cockpit.css, got %d", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "--bg-main") {
		t.Errorf("expected cockpit.css to contain '--bg-main'")
	}

	// Verify cockpit.js
	req, _ = http.NewRequest(http.MethodGet, "/portal/static/cockpit.js", nil)
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Errorf("expected 200 for /portal/static/cockpit.js, got %d", rr.Code)
	}

	// Verify htmx.min.js
	req, _ = http.NewRequest(http.MethodGet, "/portal/static/htmx.min.js", nil)
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Errorf("expected 200 for /portal/static/htmx.min.js, got %d", rr.Code)
	}
}

func TestListProfiles(t *testing.T) {
	conf := config.Config{}
	bm := browser.NewBrowserManager(t.TempDir())
	port := portal.NewPortal(conf)
	svc := service.NewService(bm, port, conf)

	router := gin.New()
	service.RegisterRoutes(router, svc, conf)

	req, _ := http.NewRequest(http.MethodGet, "/v1/profiles", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Errorf("expected 200 for /v1/profiles, got %d", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "profiles") {
		t.Errorf("expected JSON with 'profiles' key, got %s", rr.Body.String())
	}
}

func TestSlogMiddleware_QueryRedaction(t *testing.T) {
	tests := []struct {
		name      string
		target    string
		wantParts []string
		denyParts []string
	}{
		{
			name:      "valid token and sibling param",
			target:    "/v1/browsers?token=s3cr3t&proxy_server=http://proxy.example:8080",
			wantParts: []string{"token=REDACTED", "proxy_server=http%3A%2F%2Fproxy.example%3A8080"},
			denyParts: []string{"s3cr3t"},
		},
		{
			name:      "duplicate token params",
			target:    "/v1/browsers?token=first-secret&token=second-secret",
			wantParts: []string{"token=REDACTED&token=REDACTED"},
			denyParts: []string{"first-secret", "second-secret"},
		},
		{
			name:      "malformed query hides raw query",
			target:    "/v1/browsers?token=s3cr3t&bad=%ZZ",
			wantParts: []string{"[INVALID_QUERY]"},
			denyParts: []string{"s3cr3t", "bad=%ZZ"},
		},
		{
			name:      "query without token preserved",
			target:    "/v1/browsers?proxy_server=http://proxy.example:8080",
			wantParts: []string{"proxy_server=http://proxy.example:8080"},
			denyParts: []string{"REDACTED"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			logger := slog.New(slog.NewTextHandler(&buf, nil))

			router := gin.New()
			router.Use(func(c *gin.Context) {
				c.Request = c.Request.WithContext(slogctx.NewCtx(c.Request.Context(), logger))
				c.Next()
			})
			router.Use(service.SlogMiddleware())
			router.GET("/v1/browsers", func(c *gin.Context) { c.Status(http.StatusOK) })

			req := httptest.NewRequest(http.MethodGet, tt.target, nil)
			rr := httptest.NewRecorder()
			router.ServeHTTP(rr, req)

			out := buf.String()
			for _, want := range tt.wantParts {
				if !strings.Contains(out, want) {
					t.Errorf("log %q missing %q", out, want)
				}
			}
			for _, deny := range tt.denyParts {
				if strings.Contains(out, deny) {
					t.Errorf("log %q leaked %q", out, deny)
				}
			}
		})
	}
}

func TestDashboardHeadlessCheckbox(t *testing.T) {
	for _, headlessDefault := range []bool{false, true} {
		t.Run(fmt.Sprintf("headless=%v", headlessDefault), func(t *testing.T) {
			var conf config.Config
			conf.Service.Headless = headlessDefault
			bm := browser.NewBrowserManager(t.TempDir())
			port := portal.NewPortal(conf)
			svc := service.NewService(bm, port, conf)

			router := gin.New()
			service.RegisterRoutes(router, svc, conf)

			req := httptest.NewRequest(http.MethodGet, "/", nil)
			rr := httptest.NewRecorder()
			router.ServeHTTP(rr, req)
			if rr.Code != http.StatusOK {
				t.Fatalf("GET / returned %d", rr.Code)
			}

			body := rr.Body.String()
			hiddenIdx := strings.Index(body, `<input type="hidden" name="headless" value="false"`)
			if hiddenIdx == -1 {
				t.Errorf("dashboard missing hidden headless=false input: %s", body)
			}
			checkboxIdx := strings.Index(body, `id="headless"`)
			if checkboxIdx == -1 {
				t.Fatal("dashboard missing headless checkbox")
			}
			if hiddenIdx != -1 && hiddenIdx >= checkboxIdx {
				t.Errorf("expected hidden headless=false input (idx %d) before checkbox (idx %d)", hiddenIdx, checkboxIdx)
			}
			tagEnd := strings.Index(body[checkboxIdx:], ">")
			tag := body[checkboxIdx : checkboxIdx+tagEnd]
			hasChecked := strings.Contains(tag, "checked")
			if hasChecked != headlessDefault {
				t.Errorf("checkbox tag %q checked=%v, want %v", tag, hasChecked, headlessDefault)
			}
		})
	}
}

func TestServiceDefaultsAndOverrides(t *testing.T) {
	argvFile := installFakeChromium(t)

	newServer := func(t *testing.T, headless bool, proxy string) (*browser.BrowserManager, *httptest.Server) {
		t.Helper()
		var conf config.Config
		conf.Service.Headless = headless
		conf.Service.ProxyServer = proxy
		bm := browser.NewBrowserManager(t.TempDir())
		port := portal.NewPortal(conf)
		svc := service.NewService(bm, port, conf)

		router := gin.New()
		service.RegisterRoutes(router, svc, conf)
		srv := httptest.NewServer(service.NewRewriteWrapper(router.Handler()))
		t.Cleanup(func() {
			bm.ShutdownAll(context.Background())
			srv.Close()
		})
		return bm, srv
	}

	t.Run("HandleLaunch defaults, overrides, form precedence and invalid bool", func(t *testing.T) {
		bm, srv := newServer(t, true, "http://default.example:8080")
		defer bm.ShutdownAll(context.Background())

		// Omitted headless and proxy_server use defaults.
		resp, err := http.PostForm(srv.URL+"/portal/launch", url.Values{"session_id": {"s-default"}})
		if err != nil {
			t.Fatalf("launch default: %v", err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status = %d, want 200", resp.StatusCode)
		}
		args := readFakeArgv(t, argvFile)
		if !slices.Contains(args, "--headless=new") {
			t.Errorf("expected --headless=new in %v", args)
		}
		if !slices.Contains(args, "--proxy-server=http://default.example:8080") {
			t.Errorf("expected default proxy in %v", args)
		}
		_ = bm.Terminate(context.Background(), "s-default")

		// Form hidden false + checkbox true resolves to headless=true; explicit proxy overrides default.
		form := url.Values{
			"session_id":   {"s-checked"},
			"headless":     {"false", "true"},
			"proxy_server": {"http://override.example:8080"},
		}
		resp, err = http.PostForm(srv.URL+"/portal/launch", form)
		if err != nil {
			t.Fatalf("launch checked: %v", err)
		}
		_ = resp.Body.Close()
		args = readFakeArgv(t, argvFile)
		if !slices.Contains(args, "--headless=new") {
			t.Errorf("expected --headless=new for checked form, got %v", args)
		}
		if !slices.Contains(args, "--proxy-server=http://override.example:8080") {
			t.Errorf("expected override proxy in %v", args)
		}
		_ = bm.Terminate(context.Background(), "s-checked")

		// Form headless=false overrides query headless=true.
		resp, err = http.PostForm(srv.URL+"/portal/launch?headless=true", url.Values{
			"session_id": {"s-form-wins"},
			"headless":   {"false"},
		})
		if err != nil {
			t.Fatalf("launch form wins: %v", err)
		}
		_ = resp.Body.Close()
		args = readFakeArgv(t, argvFile)
		if slices.Contains(args, "--headless=new") {
			t.Errorf("expected form headless=false to override query true, got %v", args)
		}
		_ = bm.Terminate(context.Background(), "s-form-wins")

		// Query-only headless=false overrides default headless=true.
		resp, err = http.PostForm(srv.URL+"/portal/launch?headless=false", url.Values{
			"session_id": {"s-query-false"},
		})
		if err != nil {
			t.Fatalf("launch query false: %v", err)
		}
		_ = resp.Body.Close()
		args = readFakeArgv(t, argvFile)
		if slices.Contains(args, "--headless=new") {
			t.Errorf("expected query headless=false to override default true, got %v", args)
		}
		_ = bm.Terminate(context.Background(), "s-query-false")

		// Case-insensitive "ON" with whitespace enables headless.
		resp, err = http.PostForm(srv.URL+"/portal/launch", url.Values{
			"session_id": {"s-on"},
			"headless":   {" ON "},
		})
		if err != nil {
			t.Fatalf("launch ON: %v", err)
		}
		_ = resp.Body.Close()
		args = readFakeArgv(t, argvFile)
		if !slices.Contains(args, "--headless=new") {
			t.Errorf("expected --headless=new for headless=' ON ', got %v", args)
		}
		_ = bm.Terminate(context.Background(), "s-on")

		// Invalid headless returns HTTP 400 with JSON error body.
		resp, err = http.PostForm(srv.URL+"/portal/launch", url.Values{
			"session_id": {"s-bad"},
			"headless":   {"invalid"},
		})
		if err != nil {
			t.Fatalf("launch invalid: %v", err)
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("invalid headless status = %d, want 400", resp.StatusCode)
		}
		var errBody map[string]string
		if err := json.NewDecoder(resp.Body).Decode(&errBody); err != nil || errBody["error"] == "" {
			t.Errorf("expected JSON error body, got %v (err=%v)", errBody, err)
		}
	})

	t.Run("HandleLaunch honors defaultHeadless=false when omitted", func(t *testing.T) {
		bm, srv := newServer(t, false, "")
		defer bm.ShutdownAll(context.Background())

		resp, err := http.PostForm(srv.URL+"/portal/launch", url.Values{"session_id": {"s-headful-default"}})
		if err != nil {
			t.Fatalf("launch headful default: %v", err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status = %d, want 200", resp.StatusCode)
		}
		args := readFakeArgv(t, argvFile)
		if slices.Contains(args, "--headless=new") {
			t.Errorf("expected headful default without --headless=new, got %v", args)
		}
		_ = bm.Terminate(context.Background(), "s-headful-default")
	})

	t.Run("ConnectBrowser defaults, overrides and invalid bool", func(t *testing.T) {
		bm, srv := newServer(t, false, "http://default.example:8080")
		defer bm.ShutdownAll(context.Background())
		wsBase := "ws" + strings.TrimPrefix(srv.URL, "http")

		// Omitted query params inherit headful default and default proxy.
		conn, _, err := websocket.DefaultDialer.Dial(wsBase+"/v1/browsers/cb-default:connect", nil)
		if err != nil {
			t.Fatalf("dial cb-default: %v", err)
		}
		_ = conn.Close()
		args := readFakeArgv(t, argvFile)
		if slices.Contains(args, "--headless=new") {
			t.Errorf("expected headful default in %v", args)
		}
		if !slices.Contains(args, "--proxy-server=http://default.example:8080") {
			t.Errorf("expected default proxy in %v", args)
		}
		time.Sleep(50 * time.Millisecond)

		// Explicit overrides take precedence.
		conn, _, err = websocket.DefaultDialer.Dial(wsBase+"/v1/browsers/cb-override:connect?headless=true&proxy_server=http://override.example:8080", nil)
		if err != nil {
			t.Fatalf("dial cb-override: %v", err)
		}
		_ = conn.Close()
		args = readFakeArgv(t, argvFile)
		if !slices.Contains(args, "--headless=new") {
			t.Errorf("expected --headless=new override in %v", args)
		}
		if !slices.Contains(args, "--proxy-server=http://override.example:8080") {
			t.Errorf("expected override proxy in %v", args)
		}

		// Invalid headless returns HTTP 400 with JSON error body.
		resp, err := http.Get(srv.URL + "/v1/browsers/cb-bad:connect?headless=maybe")
		if err != nil {
			t.Fatalf("GET cb-bad: %v", err)
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("invalid headless status = %d, want 400", resp.StatusCode)
		}
		var errBody map[string]string
		if err := json.NewDecoder(resp.Body).Decode(&errBody); err != nil || errBody["error"] == "" {
			t.Errorf("expected JSON error body, got %v (err=%v)", errBody, err)
		}
	})

	t.Run("ConnectVNC stays headful and honors default proxy and override", func(t *testing.T) {
		bm, srv := newServer(t, true, "http://default.example:8080")
		defer bm.ShutdownAll(context.Background())
		wsBase := "ws" + strings.TrimPrefix(srv.URL, "http")

		conn, _, err := websocket.DefaultDialer.Dial(wsBase+"/v1/browsers/vnc-default:vnc?headless=true", nil)
		if err != nil {
			t.Fatalf("dial vnc-default: %v", err)
		}
		_ = conn.Close()
		args := readFakeArgv(t, argvFile)
		if slices.Contains(args, "--headless=new") {
			t.Errorf("expected ConnectVNC to stay headful, got %v", args)
		}
		if !slices.Contains(args, "--proxy-server=http://default.example:8080") {
			t.Errorf("expected default proxy in %v", args)
		}
		time.Sleep(50 * time.Millisecond)

		conn, _, err = websocket.DefaultDialer.Dial(wsBase+"/v1/browsers/vnc-override:vnc?proxy_server=http://override.example:8080", nil)
		if err != nil {
			t.Fatalf("dial vnc-override: %v", err)
		}
		_ = conn.Close()
		args = readFakeArgv(t, argvFile)
		if !slices.Contains(args, "--proxy-server=http://override.example:8080") {
			t.Errorf("expected override proxy in %v", args)
		}
	})
}

func TestV1BrowserAndProfileAPI(t *testing.T) {
	argvFile := installFakeChromium(t)
	profilesDir := t.TempDir()

	var conf config.Config
	conf.Service.Headless = true
	conf.Service.ProxyServer = "http://default.example:8080"
	conf.Service.ProfilesDir = profilesDir

	bm := browser.NewBrowserManager(profilesDir)
	port := portal.NewPortal(conf)
	svc := service.NewService(bm, port, conf)

	router := gin.New()
	service.RegisterRoutes(router, svc, conf)
	srv := httptest.NewServer(service.NewRewriteWrapper(router.Handler()))
	defer func() {
		bm.ShutdownAll(context.Background())
		srv.Close()
	}()
	wsBase := "ws" + strings.TrimPrefix(srv.URL, "http")

	t.Run("POST create, empty body, pin existing, GET, DELETE 404, HX-Request JSON", func(t *testing.T) {
		// Create pinned Session via POST /v1/browsers with HX-Request (must still return JSON).
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/browsers", strings.NewReader(`{"id":"job-42","profile_id":"work","headless":true}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("HX-Request", "true")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("POST /v1/browsers: %v", err)
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("status = %d, want 201", resp.StatusCode)
		}
		if got := resp.Header.Get("X-Session-ID"); got != "job-42" {
			t.Errorf("X-Session-ID = %q, want job-42", got)
		}
		if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "application/json") {
			t.Errorf("Content-Type = %q, want application/json", ct)
		}
		var res map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
			t.Fatalf("decode POST response: %v", err)
		}
		if res["name"] != "browsers/job-42" || res["id"] != "job-42" || res["profile_id"] != "work" || res["headless"] != true {
			t.Errorf("unexpected POST resource: %+v", res)
		}

		// Pinning existing compatible Session returns 200.
		resp2, err := http.Post(srv.URL+"/v1/browsers", "application/json", strings.NewReader(`{"id":"job-42"}`))
		if err != nil {
			t.Fatalf("POST pin existing: %v", err)
		}
		_ = resp2.Body.Close()
		if resp2.StatusCode != http.StatusOK {
			t.Errorf("re-pin status = %d, want 200", resp2.StatusCode)
		}

		// Mismatched attach returns 409 Conflict.
		respConflict, err := http.Post(srv.URL+"/v1/browsers", "application/json", strings.NewReader(`{"id":"job-42","headless":false}`))
		if err != nil {
			t.Fatalf("POST conflict: %v", err)
		}
		_ = respConflict.Body.Close()
		if respConflict.StatusCode != http.StatusConflict {
			t.Errorf("mismatch status = %d, want 409", respConflict.StatusCode)
		}

		// :vnc on running headless Session returns 409 Conflict.
		respVnc, err := http.Get(srv.URL + "/v1/browsers/job-42:vnc")
		if err != nil {
			t.Fatalf("GET :vnc on headless: %v", err)
		}
		_ = respVnc.Body.Close()
		if respVnc.StatusCode != http.StatusConflict {
			t.Errorf(":vnc on headless status = %d, want 409", respVnc.StatusCode)
		}

		// GET /v1/browsers/job-42 returns 200 JSON.
		respGet, err := http.Get(srv.URL + "/v1/browsers/job-42")
		if err != nil {
			t.Fatalf("GET job-42: %v", err)
		}
		defer func() { _ = respGet.Body.Close() }()
		if respGet.StatusCode != http.StatusOK {
			t.Fatalf("GET status = %d, want 200", respGet.StatusCode)
		}
		var getRes map[string]any
		if err := json.NewDecoder(respGet.Body).Decode(&getRes); err != nil {
			t.Fatalf("decode GET response: %v", err)
		}
		if getRes["name"] != "browsers/job-42" || getRes["id"] != "job-42" || getRes["profile_id"] != "work" || getRes["headless"] != true {
			t.Errorf("unexpected GET resource: %+v", getRes)
		}

		// DELETE /v1/profiles/work while job-42 is active returns 409.
		reqDelProf, _ := http.NewRequest(http.MethodDelete, srv.URL+"/v1/profiles/work", nil)
		respDelProf, err := http.DefaultClient.Do(reqDelProf)
		if err != nil {
			t.Fatalf("DELETE profile in use: %v", err)
		}
		_ = respDelProf.Body.Close()
		if respDelProf.StatusCode != http.StatusConflict {
			t.Errorf("DELETE active profile status = %d, want 409", respDelProf.StatusCode)
		}

		// DELETE /v1/browsers/job-42 ignores ?id= and returns JSON even with HX-Request.
		reqDel, _ := http.NewRequest(http.MethodDelete, srv.URL+"/v1/browsers/job-42?id=wrong-id", nil)
		reqDel.Header.Set("HX-Request", "true")
		respDel, err := http.DefaultClient.Do(reqDel)
		if err != nil {
			t.Fatalf("DELETE job-42: %v", err)
		}
		defer func() { _ = respDel.Body.Close() }()
		if respDel.StatusCode != http.StatusOK {
			t.Fatalf("DELETE status = %d, want 200", respDel.StatusCode)
		}
		if ct := respDel.Header.Get("Content-Type"); !strings.Contains(ct, "application/json") {
			t.Errorf("DELETE Content-Type = %q, want application/json", ct)
		}

		// Repeating DELETE /v1/browsers/job-42 and GET returns 404.
		reqDel2, _ := http.NewRequest(http.MethodDelete, srv.URL+"/v1/browsers/job-42", nil)
		respDel2, err := http.DefaultClient.Do(reqDel2)
		if err != nil {
			t.Fatalf("second DELETE job-42: %v", err)
		}
		_ = respDel2.Body.Close()
		if respDel2.StatusCode != http.StatusNotFound {
			t.Errorf("second DELETE status = %d, want 404", respDel2.StatusCode)
		}
		respGet2, err := http.Get(srv.URL + "/v1/browsers/job-42")
		if err != nil {
			t.Fatalf("GET deleted job-42: %v", err)
		}
		_ = respGet2.Body.Close()
		if respGet2.StatusCode != http.StatusNotFound {
			t.Errorf("GET deleted status = %d, want 404", respGet2.StatusCode)
		}

		// DELETE /v1/profiles/work now succeeds (200), then returns 404.
		reqDelProf2, _ := http.NewRequest(http.MethodDelete, srv.URL+"/v1/profiles/work", nil)
		respDelProf2, err := http.DefaultClient.Do(reqDelProf2)
		if err != nil {
			t.Fatalf("DELETE unused profile: %v", err)
		}
		defer func() { _ = respDelProf2.Body.Close() }()
		if respDelProf2.StatusCode != http.StatusOK {
			t.Errorf("DELETE unused profile status = %d, want 200", respDelProf2.StatusCode)
		}
		var delProfRes map[string]string
		if err := json.NewDecoder(respDelProf2.Body).Decode(&delProfRes); err != nil {
			t.Fatalf("decode DELETE profile response: %v", err)
		}
		if delProfRes["status"] != "deleted" || delProfRes["id"] != "work" {
			t.Errorf("unexpected DELETE profile payload: %+v", delProfRes)
		}
		if _, err := os.Stat(filepath.Join(profilesDir, "work")); !os.IsNotExist(err) {
			t.Errorf("expected profile directory 'work' to be removed, err=%v", err)
		}
		reqDelProf3, _ := http.NewRequest(http.MethodDelete, srv.URL+"/v1/profiles/work", nil)
		respDelProf3, err := http.DefaultClient.Do(reqDelProf3)
		if err != nil {
			t.Fatalf("DELETE missing profile: %v", err)
		}
		_ = respDelProf3.Body.Close()
		if respDelProf3.StatusCode != http.StatusNotFound {
			t.Errorf("DELETE missing profile status = %d, want 404", respDelProf3.StatusCode)
		}

		// Empty body succeeds with defaults (201), omitting profile_id for Ephemeral Sessions.
		respEmpty, err := http.Post(srv.URL+"/v1/browsers", "application/json", nil)
		if err != nil {
			t.Fatalf("POST empty body: %v", err)
		}
		defer func() { _ = respEmpty.Body.Close() }()
		if respEmpty.StatusCode != http.StatusCreated {
			t.Errorf("empty POST status = %d, want 201", respEmpty.StatusCode)
		}
		var emptyRes map[string]any
		if err := json.NewDecoder(respEmpty.Body).Decode(&emptyRes); err != nil {
			t.Fatalf("decode empty POST response: %v", err)
		}
		if _, hasProfile := emptyRes["profile_id"]; hasProfile {
			t.Errorf("expected Ephemeral Session response to omit profile_id, got %+v", emptyRes)
		}
		emptyArgs := readFakeArgv(t, argvFile)
		if !slices.Contains(emptyArgs, "--headless=new") || !slices.Contains(emptyArgs, "--proxy-server=http://default.example:8080") {
			t.Errorf("empty POST did not apply Gateway defaults, args=%v", emptyArgs)
		}
		_ = bm.Terminate(context.Background(), respEmpty.Header.Get("X-Session-ID"))

		// Malformed JSON returns 400.
		respBad, err := http.Post(srv.URL+"/v1/browsers", "application/json", strings.NewReader(`{bad`))
		if err != nil {
			t.Fatalf("POST bad json: %v", err)
		}
		_ = respBad.Body.Close()
		if respBad.StatusCode != http.StatusBadRequest {
			t.Errorf("bad JSON status = %d, want 400", respBad.StatusCode)
		}

		// Explicit empty proxy_server clears defaultProxyServer.
		respNoProxy, err := http.Post(srv.URL+"/v1/browsers", "application/json", strings.NewReader(`{"id":"no-proxy","proxy_server":""}`))
		if err != nil {
			t.Fatalf("POST empty proxy: %v", err)
		}
		_ = respNoProxy.Body.Close()
		if respNoProxy.StatusCode != http.StatusCreated {
			t.Fatalf("no-proxy status = %d, want 201", respNoProxy.StatusCode)
		}
		for _, arg := range readFakeArgv(t, argvFile) {
			if strings.HasPrefix(arg, "--proxy-server=") {
				t.Errorf("expected explicit empty proxy_server to clear default, got %q", arg)
			}
		}
		_ = bm.Terminate(context.Background(), "no-proxy")

		// 64-char profile_id with omitted id generates valid <= 64-char ID.
		longProf := strings.Repeat("p", 64)
		respLong, err := http.Post(srv.URL+"/v1/browsers", "application/json", strings.NewReader(fmt.Sprintf(`{"profile_id":%q}`, longProf)))
		if err != nil {
			t.Fatalf("POST long profile_id: %v", err)
		}
		_ = respLong.Body.Close()
		if respLong.StatusCode != http.StatusCreated {
			t.Fatalf("long profile_id status = %d, want 201", respLong.StatusCode)
		}
		genID := respLong.Header.Get("X-Session-ID")
		if len(genID) > 64 || browser.ValidateID(genID) != nil {
			t.Errorf("generated ID %q (len %d) invalid", genID, len(genID))
		}
		_ = bm.Terminate(context.Background(), genID)

		// POST /portal/terminate remains idempotent 200 for non-HTMX callers.
		respTerm, err := http.Post(srv.URL+"/portal/terminate?id=does-not-exist", "application/x-www-form-urlencoded", nil)
		if err != nil {
			t.Fatalf("POST /portal/terminate: %v", err)
		}
		_ = respTerm.Body.Close()
		if respTerm.StatusCode != http.StatusOK {
			t.Errorf("POST /portal/terminate missing status = %d, want 200", respTerm.StatusCode)
		}
	})

	t.Run("ID validation and extra_args ignored", func(t *testing.T) {
		_ = os.Remove(argvFile)
		beforeEntries, err := os.ReadDir(profilesDir)
		if err != nil {
			t.Fatalf("readdir profilesDir: %v", err)
		}

		assertJSON400 := func(t *testing.T, label string, resp *http.Response) {
			t.Helper()
			defer func() { _ = resp.Body.Close() }()
			if resp.StatusCode != http.StatusBadRequest {
				t.Errorf("%s status = %d, want 400", label, resp.StatusCode)
				return
			}
			var body map[string]string
			if err := json.NewDecoder(resp.Body).Decode(&body); err != nil || body["error"] == "" {
				t.Errorf("%s expected JSON error body, got %v (err=%v)", label, body, err)
			}
		}

		for _, badID := range []string{"a..b", ".hidden", strings.Repeat("x", 65)} {
			resp, err := http.Get(srv.URL + "/v1/browsers/" + badID)
			if err != nil {
				t.Fatalf("GET bad ID %q: %v", badID, err)
			}
			assertJSON400(t, "GET /v1/browsers/"+badID, resp)

			reqDelB, _ := http.NewRequest(http.MethodDelete, srv.URL+"/v1/browsers/"+badID, nil)
			respDelB, err := http.DefaultClient.Do(reqDelB)
			if err != nil {
				t.Fatalf("DELETE bad browser %q: %v", badID, err)
			}
			assertJSON400(t, "DELETE /v1/browsers/"+badID, respDelB)

			reqDelP, _ := http.NewRequest(http.MethodDelete, srv.URL+"/v1/profiles/"+badID, nil)
			respDelP, err := http.DefaultClient.Do(reqDelP)
			if err != nil {
				t.Fatalf("DELETE bad profile %q: %v", badID, err)
			}
			assertJSON400(t, "DELETE /v1/profiles/"+badID, respDelP)
		}

		// Colon in ID reaching handler via custom method returns 400 JSON.
		respColon, err := http.Get(srv.URL + "/v1/browsers/id:withcolon:connect")
		if err != nil {
			t.Fatalf("GET id:withcolon:connect: %v", err)
		}
		assertJSON400(t, "GET /v1/browsers/id:withcolon:connect", respColon)

		// Body, form and query invalid IDs return 400 JSON.
		for _, badID := range []string{"../etc", "foo/bar", "a..b", ".hidden", "id:withcolon", strings.Repeat("y", 65)} {
			respPostID, err := http.Post(srv.URL+"/v1/browsers", "application/json", strings.NewReader(fmt.Sprintf(`{"id":%q}`, badID)))
			if err != nil {
				t.Fatalf("POST bad id %q: %v", badID, err)
			}
			assertJSON400(t, "POST id="+badID, respPostID)

			respPostProf, err := http.Post(srv.URL+"/v1/browsers", "application/json", strings.NewReader(fmt.Sprintf(`{"profile_id":%q}`, badID)))
			if err != nil {
				t.Fatalf("POST bad profile_id %q: %v", badID, err)
			}
			assertJSON400(t, "POST profile_id="+badID, respPostProf)

			respLaunch, err := http.PostForm(srv.URL+"/portal/launch", url.Values{"session_id": {badID}})
			if err != nil {
				t.Fatalf("launch bad session_id %q: %v", badID, err)
			}
			assertJSON400(t, "launch session_id="+badID, respLaunch)

			respLaunchProf, err := http.PostForm(srv.URL+"/portal/launch", url.Values{"profile_id": {badID}})
			if err != nil {
				t.Fatalf("launch bad profile_id %q: %v", badID, err)
			}
			assertJSON400(t, "launch profile_id="+badID, respLaunchProf)

			respTerm, err := http.PostForm(srv.URL+"/portal/terminate", url.Values{"id": {badID}})
			if err != nil {
				t.Fatalf("terminate bad id %q: %v", badID, err)
			}
			assertJSON400(t, "terminate id="+badID, respTerm)

			q := url.QueryEscape(badID)
			respConnProf, err := http.Get(srv.URL + "/v1/browsers/valid-id:connect?profile_id=" + q)
			if err != nil {
				t.Fatalf("connect bad profile_id %q: %v", badID, err)
			}
			assertJSON400(t, "connect profile_id="+badID, respConnProf)

			respVncProf, err := http.Get(srv.URL + "/v1/browsers/valid-id:vnc?profile_id=" + q)
			if err != nil {
				t.Fatalf("vnc bad profile_id %q: %v", badID, err)
			}
			assertJSON400(t, "vnc profile_id="+badID, respVncProf)
		}

		// Multi-segment and colon-rewritten paths return 404 at routing time via RewriteWrapper/Gin.
		for _, rawPath := range []string{"/v1/browsers/../etc", "/v1/browsers/foo/bar", "/v1/browsers/id:withcolon", "/v1/profiles/foo/bar", "/v1/profiles/id:withcolon"} {
			respGet, err := http.Get(srv.URL + rawPath)
			if err != nil {
				t.Fatalf("GET raw %s: %v", rawPath, err)
			}
			_ = respGet.Body.Close()
			if respGet.StatusCode != http.StatusNotFound {
				t.Errorf("GET %s status = %d, want 404", rawPath, respGet.StatusCode)
			}
			reqDel, _ := http.NewRequest(http.MethodDelete, srv.URL+rawPath, nil)
			respDel, err := http.DefaultClient.Do(reqDel)
			if err != nil {
				t.Fatalf("DELETE raw %s: %v", rawPath, err)
			}
			_ = respDel.Body.Close()
			if respDel.StatusCode != http.StatusNotFound {
				t.Errorf("DELETE %s status = %d, want 404", rawPath, respDel.StatusCode)
			}
		}

		// Ensure no Chromium launch or profile directory creation occurred for invalid IDs.
		if _, err := os.Stat(argvFile); !os.IsNotExist(err) {
			t.Errorf("expected no Chromium launch on invalid IDs, argvFile err=%v", err)
		}
		afterEntries, err := os.ReadDir(profilesDir)
		if err != nil {
			t.Fatalf("readdir profilesDir after invalid IDs: %v", err)
		}
		if len(afterEntries) != len(beforeEntries) {
			t.Errorf("expected no new profile dirs on invalid IDs, before=%d after=%d", len(beforeEntries), len(afterEntries))
		}

		// extra_args is ignored on :connect.
		conn, _, err := websocket.DefaultDialer.Dial(wsBase+"/v1/browsers/safe-args:connect?extra_args=--disable-web-security", nil)
		if err != nil {
			t.Fatalf("dial safe-args: %v", err)
		}
		_ = conn.Close()
		for _, arg := range readFakeArgv(t, argvFile) {
			if arg == "--disable-web-security" {
				t.Error("Chromium received forbidden extra_args flag --disable-web-security")
			}
		}
	})
}

func TestPortalStaticAssetsAndOfflineNoVNC(t *testing.T) {
	const testSecret = "sk_portal_test_secret"
	var conf config.Config
	conf.Service.Secret = testSecret
	mgr := browser.NewBrowserManager(t.TempDir())
	p := portal.NewPortal(conf)
	svc := service.NewService(mgr, p, conf)

	router := gin.New()
	service.RegisterRoutes(router, svc, conf)
	srv := httptest.NewServer(service.NewRewriteWrapper(router.Handler()))
	defer srv.Close()

	noRedirect := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	readBody := func(t *testing.T, resp *http.Response) string {
		t.Helper()
		defer func() { _ = resp.Body.Close() }()
		b, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("read body: %v", err)
		}
		return string(b)
	}

	// Public static assets and favicon return 200 with Cache-Control without authentication.
	publicAssets := []struct {
		path        string
		contentType string
		cache       bool
	}{
		{path: "/login", cache: false},
		{path: "/favicon.ico", contentType: "image/svg+xml", cache: true},
		{path: "/portal/static/favicon.svg", contentType: "image/svg+xml", cache: true},
		{path: "/portal/static/cdp_client.js", cache: true},
		{path: "/portal/static/novnc/core/rfb.js", cache: true},
		{path: "/portal/static/novnc/vendor/pako/lib/zlib/inflate.js", cache: true},
		{path: "/portal/static/novnc/LICENSE.txt", cache: true},
		{path: "/portal/static/novnc/AUTHORS", cache: true},
		{path: "/portal/static/novnc/docs/LICENSE.MPL-2.0", cache: true},
		{path: "/portal/static/novnc/vendor/pako/LICENSE", cache: true},
	}

	var loginHTML string
	for _, asset := range publicAssets {
		resp, err := noRedirect.Get(srv.URL + asset.path)
		if err != nil {
			t.Fatalf("GET %s: %v", asset.path, err)
		}
		body := readBody(t, resp)
		if resp.StatusCode != http.StatusOK {
			t.Errorf("unauthenticated GET %s status = %d, want 200", asset.path, resp.StatusCode)
		}
		if asset.contentType != "" && !strings.Contains(resp.Header.Get("Content-Type"), asset.contentType) {
			t.Errorf("GET %s Content-Type = %q, want substring %q", asset.path, resp.Header.Get("Content-Type"), asset.contentType)
		}
		if asset.cache && resp.Header.Get("Cache-Control") != "public, max-age=3600" {
			t.Errorf("GET %s Cache-Control = %q, want %q", asset.path, resp.Header.Get("Cache-Control"), "public, max-age=3600")
		}
		if asset.path == "/login" {
			loginHTML = body
		}
	}

	// HEAD requests on static files return 200 with Cache-Control.
	for _, headPath := range []string{"/portal/static/novnc/core/rfb.js", "/portal/static/favicon.svg"} {
		req, _ := http.NewRequest(http.MethodHead, srv.URL+headPath, nil)
		resp, err := noRedirect.Do(req)
		if err != nil {
			t.Fatalf("HEAD %s: %v", headPath, err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("HEAD %s status = %d, want 200", headPath, resp.StatusCode)
		}
		if resp.Header.Get("Cache-Control") != "public, max-age=3600" {
			t.Errorf("HEAD %s Cache-Control = %q, want %q", headPath, resp.Header.Get("Cache-Control"), "public, max-age=3600")
		}
	}

	// Verify cockpit.css polish rules and absence of hardcoded #6b7280.
	cssResp, err := noRedirect.Get(srv.URL + "/portal/static/cockpit.css")
	if err != nil {
		t.Fatalf("GET cockpit.css: %v", err)
	}
	cssBody := readBody(t, cssResp)
	if cssResp.StatusCode != http.StatusOK {
		t.Fatalf("GET cockpit.css status = %d, want 200", cssResp.StatusCode)
	}
	if strings.Contains(cssBody, "#6b7280") {
		t.Error("cockpit.css must not contain hardcoded #6b7280")
	}
	for _, rule := range []string{
		"--text-muted: #94a3b8;",
		"display: flex;",
		"flex-direction: column;",
		"justify-content: center;",
		"align-items: center;",
		"flex: 1;",
		"bottom: 84px;",
		"right: 24px;",
		"pointer-events: none;",
		"color-scheme: dark;",
		"accent-color: var(--primary);",
	} {
		if !strings.Contains(cssBody, rule) {
			t.Errorf("cockpit.css missing rule %q", rule)
		}
	}

	// Unauthenticated HTML GETs to protected pages redirect to /login.
	for _, protectedPage := range []string{"/", "/cdp", "/vnc"} {
		req, _ := http.NewRequest(http.MethodGet, srv.URL+protectedPage, nil)
		req.Header.Set("Accept", "text/html")
		resp, err := noRedirect.Do(req)
		if err != nil {
			t.Fatalf("unauthenticated GET %s: %v", protectedPage, err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/login" {
			t.Errorf("unauthenticated GET %s = %d Location=%q, want 302 /login", protectedPage, resp.StatusCode, resp.Header.Get("Location"))
		}
	}

	// Authenticated pages return 200 with favicon link and zero external asset URLs.
	pages := map[string]string{
		"/login": loginHTML,
	}
	for _, page := range []string{"/", "/cdp", "/vnc"} {
		req, _ := http.NewRequest(http.MethodGet, srv.URL+page, nil)
		req.Header.Set("Authorization", "Bearer "+testSecret)
		resp, err := noRedirect.Do(req)
		if err != nil {
			t.Fatalf("authenticated GET %s: %v", page, err)
		}
		body := readBody(t, resp)
		if resp.StatusCode != http.StatusOK {
			t.Errorf("authenticated GET %s status = %d, want 200", page, resp.StatusCode)
		}
		pages[page] = body
	}

	externalAttrRe := regexp.MustCompile(`(?i)(?:src|href)\s*=\s*["'](?:https?:)?//`)
	externalImportRe := regexp.MustCompile(`(?i)\bimport\b[^;"']*["'](?:https?:)?//`)
	for page, body := range pages {
		if !strings.Contains(body, `<link rel="icon" type="image/svg+xml" href="/portal/static/favicon.svg"`) {
			t.Errorf("page %s missing local SVG favicon link", page)
		}
		if strings.Contains(body, "cdn.jsdelivr.net") {
			t.Errorf("page %s still references cdn.jsdelivr.net", page)
		}
		if externalAttrRe.MatchString(body) {
			t.Errorf("page %s contains external src/href URL", page)
		}
		if externalImportRe.MatchString(body) {
			t.Errorf("page %s contains external ES import URL", page)
		}
	}

	if strings.Contains(pages["/"], "novnc/core/rfb.js") {
		t.Error("Cockpit / should not eagerly import novnc/core/rfb.js")
	}
	if strings.Contains(pages["/login"], "novnc/core/rfb.js") {
		t.Error("Login /login should not eagerly import novnc/core/rfb.js")
	}
	if !strings.Contains(pages["/vnc"], `import RFB from "/portal/static/novnc/core/rfb.js"`) {
		t.Error("Standalone /vnc must import /portal/static/novnc/core/rfb.js")
	}

	navIDs := []string{
		`id="cdp-nav-bar"`,
		`id="cdp-back"`,
		`id="cdp-forward"`,
		`id="cdp-reload"`,
		`id="cdp-url-form"`,
		`id="cdp-url-input"`,
		`id="cdp-go"`,
		`src="/portal/static/cdp_client.js"`,
	}
	disabledControlPatterns := []*regexp.Regexp{
		regexp.MustCompile(`<button[^>]*id="cdp-back"[^>]*\bdisabled\b`),
		regexp.MustCompile(`<button[^>]*id="cdp-forward"[^>]*\bdisabled\b`),
		regexp.MustCompile(`<button[^>]*id="cdp-reload"[^>]*\bdisabled\b`),
		regexp.MustCompile(`<input[^>]*id="cdp-url-input"[^>]*\bdisabled\b`),
		regexp.MustCompile(`<button[^>]*id="cdp-go"[^>]*\bdisabled\b`),
	}
	for _, page := range []string{"/", "/cdp"} {
		for _, needle := range navIDs {
			if !strings.Contains(pages[page], needle) {
				t.Errorf("page %s missing %s", page, needle)
			}
		}
		for _, pat := range disabledControlPatterns {
			if !pat.MatchString(pages[page]) {
				t.Errorf("page %s control matching %s should start disabled", page, pat.String())
			}
		}
	}

	// Empty /portal/sessions fragment uses var(--text-muted) rather than #6b7280.
	sessReq, _ := http.NewRequest(http.MethodGet, srv.URL+"/portal/sessions", nil)
	sessReq.Header.Set("Authorization", "Bearer "+testSecret)
	sessResp, err := noRedirect.Do(sessReq)
	if err != nil {
		t.Fatalf("GET /portal/sessions: %v", err)
	}
	sessBody := readBody(t, sessResp)
	if sessResp.StatusCode != http.StatusOK {
		t.Errorf("GET /portal/sessions status = %d, want 200", sessResp.StatusCode)
	}
	if strings.Contains(sessBody, "#6b7280") || !strings.Contains(sessBody, "var(--text-muted)") {
		t.Errorf("empty /portal/sessions should use var(--text-muted) without #6b7280: %s", sessBody)
	}

	// SessionsList renders data-headless and passes headless flag into cockpit.attach.
	var rendered strings.Builder
	if err := templates.SessionsList([]browser.ProfileConfig{
		{ID: "hl-1", Headless: true},
		{ID: "hf-1", Headless: false},
	}).Render(context.Background(), &rendered); err != nil {
		t.Fatalf("render SessionsList: %v", err)
	}
	sessionsHTML := rendered.String()
	for _, want := range []string{
		`data-id="hl-1" data-headless="true"`,
		`cockpit.attach('hl-1', 'cdp', true)`,
		`data-id="hf-1" data-headless="false"`,
		`cockpit.attach('hf-1', 'cdp', false)`,
	} {
		if !strings.Contains(sessionsHTML, want) {
			t.Errorf("SessionsList HTML missing %q", want)
		}
	}
}
