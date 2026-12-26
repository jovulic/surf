package service

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/wire"
	"github.com/jovulic/surf/pxy/internal/config"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var WireSet = wire.NewSet(
	NewService,
	WireServer,
)

// RegisterRoutes defines public and authenticated endpoints.
func RegisterRoutes(router *gin.Engine, h *Service, conf config.Config) {
	router.GET("/health", h.Health)
	router.GET("/metrics", gin.WrapH(promhttp.Handler()))
	router.GET("/favicon.ico", h.portal.ServeFavicon)

	// Mount the Portal static asset file server publicly for stylesheet and script access.
	h.portal.RegisterStaticFS(router)

	// Public authentication endpoints.
	router.GET("/login", h.ServeLogin)
	router.POST("/login", h.HandleLogin)
	router.GET("/logout", h.HandleLogout)

	authGroup := router.Group("/")
	authGroup.Use(AuthMiddleware(conf.Service.Secret))
	authGroup.GET("/", h.ServeDashboard)
	authGroup.GET("/portal/sessions", h.ServeSessions)
	authGroup.POST("/portal/launch", h.HandleLaunch)
	authGroup.POST("/portal/terminate", h.TerminateBrowser)
	authGroup.POST("/v1/browsers", h.CreateBrowser)
	authGroup.GET("/v1/browsers", h.ListBrowsers)
	authGroup.GET("/v1/browsers/:browser_id", h.GetBrowser)
	authGroup.DELETE("/v1/browsers/:browser_id", h.DeleteBrowser)
	authGroup.GET("/cdp", h.ServeCDPViewer)
	authGroup.GET("/vnc", h.ServeVNCViewer)

	// Individual API endpoints (after path rewriting).
	authGroup.GET("/v1/browsers/:browser_id/connect", h.ConnectBrowser)
	authGroup.GET("/v1/browsers/:browser_id/vnc", h.ConnectVNC)
	authGroup.GET("/v1/profiles", h.ListProfiles)
	authGroup.DELETE("/v1/profiles/:profile_id", h.DeleteProfile)
}

// WireServer sets up the Gin engine and returns the HTTP server.
func WireServer(
	ctx context.Context,
	conf config.Config,
	h *Service,
) (*http.Server, error) {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()

	router.Use(SlogMiddleware(), gin.Recovery())

	RegisterRoutes(router, h, conf)

	server := &http.Server{
		Addr:              conf.Service.BindAddress,
		Handler:           NewRewriteWrapper(router.Handler()),
		ReadHeaderTimeout: 3 * time.Second,
	}

	return server, nil
}
