package service

import (
	"net/http"
	"strings"
)

// RewriteWrapper transparently translates colon-delimited custom methods (e.g. /v1/browsers/my-id:vnc)
// into standard slash-based segments (e.g. /v1/browsers/my-id/vnc) before the Gin router runs.
type RewriteWrapper struct {
	handler http.Handler
}

// NewRewriteWrapper initializes a new RewriteWrapper.
func NewRewriteWrapper(handler http.Handler) *RewriteWrapper {
	return &RewriteWrapper{
		handler: handler,
	}
}

// ServeHTTP intercepts incoming HTTP requests and rewrites colon custom methods to slashes.
func (w *RewriteWrapper) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	if idx := strings.LastIndex(r.URL.Path, ":"); idx != -1 {
		r.URL.Path = r.URL.Path[:idx] + "/" + r.URL.Path[idx+1:]
	}
	w.handler.ServeHTTP(rw, r)
}
