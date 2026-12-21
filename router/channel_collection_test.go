package router

import (
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/service/authz"
	"github.com/gin-gonic/gin"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestChannelCollectionSlashCompatibility(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.RedirectTrailingSlash = false
	registerChannelRoutes(engine.Group("/api"))
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut} {
		for _, suffix := range []string{"", "/"} {
			req := httptest.NewRequest(method, "/api/channel"+suffix, nil)
			out := httptest.NewRecorder()
			engine.ServeHTTP(out, req)
			if out.Code != http.StatusUnauthorized {
				t.Errorf("%s /api/channel%s: want 401 through auth, got %d: %s", method, suffix, out.Code, out.Body.String())
			}
		}
		var permission authz.Permission
		found := false
		for _, r := range channelPermissionRoutes {
			if r.method == method && r.path == "/" {
				permission = r.permission
				found = true
			}
		}
		if !found {
			t.Fatalf("canonical permission missing: %s", method)
		}
		alias := false
		for _, r := range channelPermissionRoutes {
			if r.method == method && r.path == "" {
				alias = true
				if r.permission != permission {
					t.Errorf("alias permission mismatch: %s", method)
				}
			}
		}
		if !alias {
			t.Errorf("slashless permission-guarded alias missing: %s", method)
		}
		if _, ok := middleware.AccessTokenRouteRule(method + " /api/channel"); !ok {
			t.Errorf("alias scope declaration missing: %s", method)
		}
	}
}
