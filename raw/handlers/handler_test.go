package handlers

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/a-h/depot/metrics"
	"github.com/a-h/depot/storage"
	"github.com/google/go-cmp/cmp"
)

var _ storage.Storage = (*fakeStorage)(nil)

type fakeStorage struct {
	m         sync.Mutex
	keyToFile map[string][]byte
}

func newFakeStorage(keyToFile map[string][]byte) *fakeStorage {
	s := &fakeStorage{keyToFile: map[string][]byte{}}
	maps.Copy(s.keyToFile, keyToFile)
	return s
}

func (s *fakeStorage) Stat(ctx context.Context, filename string) (size int64, exists bool, err error) {
	s.m.Lock()
	defer s.m.Unlock()
	data, exists := s.keyToFile[filename]
	return int64(len(data)), exists, nil
}

func (s *fakeStorage) Get(ctx context.Context, filename string) (r io.ReadCloser, exists bool, err error) {
	s.m.Lock()
	defer s.m.Unlock()
	data, exists := s.keyToFile[filename]
	if !exists {
		return nil, false, nil
	}
	return io.NopCloser(bytes.NewReader(data)), true, nil
}

func (s *fakeStorage) Put(ctx context.Context, filename string) (w io.WriteCloser, err error) {
	return &fakeWriter{storage: s, filename: filename}, nil
}

func (s *fakeStorage) GetFiles() map[string][]byte {
	s.m.Lock()
	defer s.m.Unlock()
	return maps.Clone(s.keyToFile)
}

type fakeWriter struct {
	storage  *fakeStorage
	filename string
	buf      bytes.Buffer
}

func (w *fakeWriter) Write(p []byte) (n int, err error) {
	return w.buf.Write(p)
}

func (w *fakeWriter) Close() error {
	w.storage.m.Lock()
	defer w.storage.m.Unlock()
	w.storage.keyToFile[w.filename] = w.buf.Bytes()
	return nil
}

type request struct {
	method               string
	path                 string
	body                 string
	withoutContentLength bool
}

type response struct {
	Status        int
	ContentType   string
	ContentLength string
	Body          string
}

func TestHandler(t *testing.T) {
	tests := []struct {
		name          string
		files         map[string][]byte
		requests      []request
		expected      []response
		expectedFiles map[string][]byte
	}{
		{
			name: "a file can be put and then retrieved",
			requests: []request{
				{method: http.MethodPut, path: "/releases/v1.0.0/app.tar.gz", body: "archive"},
				{method: http.MethodGet, path: "/releases/v1.0.0/app.tar.gz"},
			},
			expected: []response{
				{Status: http.StatusOK},
				{Status: http.StatusOK, ContentType: "application/gzip", Body: "archive"},
			},
			expectedFiles: map[string][]byte{"releases/v1.0.0/app.tar.gz": []byte("archive")},
		},
		{
			name:  "a second put replaces the file",
			files: map[string][]byte{"manifests/project.json": []byte(`{"v":1}`)},
			requests: []request{
				{method: http.MethodPut, path: "/manifests/project.json", body: `{"v":2}`},
				{method: http.MethodGet, path: "/manifests/project.json"},
			},
			expected: []response{
				{Status: http.StatusOK},
				{Status: http.StatusOK, ContentType: "application/json", Body: `{"v":2}`},
			},
			expectedFiles: map[string][]byte{"manifests/project.json": []byte(`{"v":2}`)},
		},
		{
			name:  "unknown extensions are served as octet streams",
			files: map[string][]byte{"files/data.depotunknown": []byte("data")},
			requests: []request{
				{method: http.MethodGet, path: "/files/data.depotunknown"},
			},
			expected: []response{
				{Status: http.StatusOK, ContentType: "application/octet-stream", Body: "data"},
			},
			expectedFiles: map[string][]byte{"files/data.depotunknown": []byte("data")},
		},
		{
			name:  "head returns the content type and length without the body",
			files: map[string][]byte{"manifests/project.json": []byte(`{"v":1}`)},
			requests: []request{
				{method: http.MethodHead, path: "/manifests/project.json"},
			},
			expected: []response{
				{Status: http.StatusOK, ContentType: "application/json", ContentLength: "7"},
			},
			expectedFiles: map[string][]byte{"manifests/project.json": []byte(`{"v":1}`)},
		},
		{
			name: "get returns not found for a missing path",
			requests: []request{
				{method: http.MethodGet, path: "/releases/missing.txt"},
			},
			expected: []response{
				{Status: http.StatusNotFound, ContentType: "text/plain; charset=utf-8", Body: "not found\n"},
			},
			expectedFiles: map[string][]byte{},
		},
		{
			name: "head returns not found for a missing path",
			requests: []request{
				{method: http.MethodHead, path: "/releases/missing.txt"},
			},
			expected: []response{
				{Status: http.StatusNotFound, ContentType: "text/plain; charset=utf-8", Body: "not found\n"},
			},
			expectedFiles: map[string][]byte{},
		},
		{
			name: "uploads without a content length are stored",
			requests: []request{
				{method: http.MethodPut, path: "/releases/app.bin", body: "data", withoutContentLength: true},
				{method: http.MethodGet, path: "/releases/app.bin"},
			},
			expected: []response{
				{Status: http.StatusOK},
				{Status: http.StatusOK, ContentType: "application/octet-stream", Body: "data"},
			},
			expectedFiles: map[string][]byte{"releases/app.bin": []byte("data")},
		},
		{
			name: "methods other than get, head, and put are rejected",
			requests: []request{
				{method: http.MethodDelete, path: "/releases/app.bin"},
			},
			expected: []response{
				{Status: http.StatusMethodNotAllowed, ContentType: "text/plain; charset=utf-8", Body: "method DELETE not allowed\n"},
			},
			expectedFiles: map[string][]byte{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newFakeStorage(tt.files)
			h := New(slog.New(slog.DiscardHandler), s, metrics.Metrics{})

			var actual []response
			for _, req := range tt.requests {
				actual = append(actual, serveRequest(h, req))
			}

			if diff := cmp.Diff(tt.expected, actual); diff != "" {
				t.Errorf("unexpected responses (-expected +actual):\n%s", diff)
			}
			if diff := cmp.Diff(tt.expectedFiles, s.GetFiles()); diff != "" {
				t.Errorf("unexpected stored files (-expected +actual):\n%s", diff)
			}
		})
	}
}

func TestHandlerRejectsInvalidPaths(t *testing.T) {
	paths := []struct {
		name string
		path string
	}{
		{name: "an empty path is rejected", path: "/"},
		{name: "a repository without a file path is rejected", path: "/releases"},
		{name: "a repository with a trailing slash is rejected", path: "/releases/"},
		{name: "a missing repository name is rejected", path: "//app.tar.gz"},
		{name: "empty segments are rejected", path: "/releases//app.tar.gz"},
		{name: "current directory segments are rejected", path: "/releases/./app.tar.gz"},
		{name: "parent directory segments are rejected", path: "/releases/../app.tar.gz"},
		{name: "a parent directory repository is rejected", path: "/../etc/passwd"},
		{name: "spaces are rejected", path: "/releases/my app.tar.gz"},
		{name: "backslashes are rejected", path: `/releases/..\app.tar.gz`},
		{name: "non-ASCII characters are rejected", path: "/releases/café.txt"},
	}
	expected := response{
		Status:      http.StatusBadRequest,
		ContentType: "text/plain; charset=utf-8",
		Body:        "invalid path: expected /<repository>/<path> with segments containing only A-Z, a-z, 0-9, '.', '_', or '-'\n",
	}
	for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodPut} {
		for _, tt := range paths {
			t.Run(method+" "+tt.name, func(t *testing.T) {
				s := newFakeStorage(nil)
				h := New(slog.New(slog.DiscardHandler), s, metrics.Metrics{})

				actual := serveRequest(h, request{method: method, path: tt.path, body: "data"})

				if diff := cmp.Diff(expected, actual); diff != "" {
					t.Errorf("unexpected response (-expected +actual):\n%s", diff)
				}
				if diff := cmp.Diff(map[string][]byte{}, s.GetFiles()); diff != "" {
					t.Errorf("unexpected stored files (-expected +actual):\n%s", diff)
				}
			})
		}
	}
}

func serveRequest(h http.Handler, req request) response {
	r := httptest.NewRequest(req.method, "/", strings.NewReader(req.body))
	r.URL.Path = req.path
	if req.withoutContentLength {
		r.ContentLength = -1
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return response{
		Status:        w.Code,
		ContentType:   w.Header().Get("Content-Type"),
		ContentLength: w.Header().Get("Content-Length"),
		Body:          w.Body.String(),
	}
}
