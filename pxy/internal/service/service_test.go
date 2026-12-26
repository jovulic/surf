package service_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jovulic/surf/pxy/internal/browser"
	"github.com/jovulic/surf/pxy/internal/config"
	"github.com/jovulic/surf/pxy/internal/portal"
	"github.com/jovulic/surf/pxy/internal/service"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	os.Exit(m.Run())
}

func TestHealth(t *testing.T) {
	pm := browser.NewBrowserManager()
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
	bm := browser.NewBrowserManager()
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

	// 3. POST /login with valid token sets cookie and redirects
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

	// 5. GET /logout clears cookie and redirects to /login
	req, _ = http.NewRequest(http.MethodGet, "/logout", nil)
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusSeeOther {
		t.Errorf("expected 303 for logout, got %d", rr.Code)
	}
	if loc := rr.Header().Get("Location"); loc != "/login" {
		t.Errorf("expected Location /login after logout, got %s", loc)
	}
}

func TestDashboardAndTerminate(t *testing.T) {
	conf := config.Config{}
	bm := browser.NewBrowserManager()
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
	defer bm.Terminate(context.Background(), launchID)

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
	defer bm.Terminate(context.Background(), generatedID)
}

func TestStaticAssets(t *testing.T) {
	conf := config.Config{}
	bm := browser.NewBrowserManager()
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
	bm := browser.NewBrowserManager()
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
