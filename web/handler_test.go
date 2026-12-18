package web

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestGetRequestBaseURL(t *testing.T) {
	tests := []struct {
		name     string
		tls      bool
		headers  map[string]string
		expected string
	}{
		{name: "plain requests use http and the request host", expected: "http://depot.example.com"},
		{name: "TLS requests use https", tls: true, expected: "https://depot.example.com"},
		{name: "the forwarded protocol is used", headers: map[string]string{"X-Forwarded-Proto": "https"}, expected: "https://depot.example.com"},
		{name: "the base URL header from a proxy is used", headers: map[string]string{BaseURLHeader: "http://localhost:43407"}, expected: "http://localhost:43407"},
		{name: "the base URL header takes precedence over the forwarded protocol", headers: map[string]string{BaseURLHeader: "http://localhost:43407", "X-Forwarded-Proto": "https"}, expected: "http://localhost:43407"},
		{name: "a base URL header with a path is ignored", headers: map[string]string{BaseURLHeader: "http://localhost:43407/path"}, expected: "http://depot.example.com"},
		{name: "a base URL header with a non-HTTP scheme is ignored", headers: map[string]string{BaseURLHeader: "javascript:alert(1)"}, expected: "http://depot.example.com"},
		{name: "a base URL header with user info is ignored", headers: map[string]string{BaseURLHeader: "http://user@localhost:43407"}, expected: "http://depot.example.com"},
		{name: "a base URL header with a query is ignored", headers: map[string]string{BaseURLHeader: "http://localhost:43407?a=b"}, expected: "http://depot.example.com"},
		{name: "an unparseable base URL header is ignored", headers: map[string]string{BaseURLHeader: "http://%zz"}, expected: "http://depot.example.com"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "http://depot.example.com/docs/auth", nil)
			if tt.tls {
				r.TLS = &tls.ConnectionState{}
			}
			for k, v := range tt.headers {
				r.Header.Set(k, v)
			}
			if diff := cmp.Diff(tt.expected, getRequestBaseURL(r)); diff != "" {
				t.Error(diff)
			}
		})
	}
}
