package routes_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/a-h/depot/auth"
	"github.com/a-h/depot/metrics"
	"github.com/a-h/depot/routes"
	"github.com/google/go-cmp/cmp"
	"golang.org/x/crypto/ssh"
)

func TestDocumentationIsPublicWhenReadsRequireAuthentication(t *testing.T) {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("failed to generate key: %v", err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatalf("failed to create signer: %v", err)
	}
	authConfig := &auth.AuthConfig{
		Keys:               []auth.AuthorizedKey{{Permission: auth.PermissionRead, PublicKey: signer.PublicKey()}},
		RequireAuthForRead: true,
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler, err := routes.New(log, routes.HandlerConfig{}, authConfig, metrics.Metrics{})
	if err != nil {
		t.Fatalf("failed to create routes: %v", err)
	}

	tests := []struct {
		name     string
		path     string
		expected int
	}{
		{name: "the overview page is public", path: "/", expected: http.StatusOK},
		{name: "the authentication docs are public", path: "/docs/auth", expected: http.StatusOK},
		{name: "the TLS docs are public", path: "/docs/tls", expected: http.StatusOK},
		{name: "the favicon is public", path: "/favicon.svg", expected: http.StatusOK},
		{name: "unknown pages are not found", path: "/unknown", expected: http.StatusNotFound},
		{name: "go modules require authentication", path: "/go/github.com/a-h/templ/@v/list", expected: http.StatusUnauthorized},
		{name: "the nix cache requires authentication", path: "/nix/nix-cache-info", expected: http.StatusUnauthorized},
		{name: "npm packages require authentication", path: "/npm/express", expected: http.StatusUnauthorized},
		{name: "python packages require authentication", path: "/python/simple/requests/", expected: http.StatusUnauthorized},
		{name: "raw files require authentication", path: "/raw/releases/app.tar.gz", expected: http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tt.path, nil))
			if diff := cmp.Diff(tt.expected, w.Code); diff != "" {
				t.Error(diff)
			}
		})
	}
}
