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

	// Mount the Portal static asset file server.
	h.portal.RegisterStaticFS(router)

	authGroup := router.Group("/")
	authGroup.Use(AuthMiddleware(conf.Service.Secret))
	authGroup.GET("/", h.ServeDashboard)
	authGroup.GET("/cdp", h.ServeCDPViewer)
	authGroup.GET("/vnc", h.ServeVNCViewer)

	// Individual API endpoints (after path rewriting).
	authGroup.GET("/v1/browsers/:browser_id/connect", h.ConnectBrowser)
	authGroup.GET("/v1/browsers/:browser_id/vnc", h.ConnectVNC)
	authGroup.GET("/v1/browsers", h.ListBrowsers)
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
