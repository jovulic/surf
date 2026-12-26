package service_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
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
