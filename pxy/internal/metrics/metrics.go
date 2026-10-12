// Package metrics provides Prometheus metrics for the Portal Proxy.
// It tracks active WebSocket sessions and other telemetry.
package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var ActiveSessions = promauto.NewGauge(prometheus.GaugeOpts{
	Name: "surf_active_sessions",
	Help: "Number of active CDP websocket proxy sessions",
})
