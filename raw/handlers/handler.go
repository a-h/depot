package handlers

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/a-h/depot/metrics"
	"github.com/a-h/depot/storage"
)

// New creates an HTTP handler that stores and serves arbitrary files at client chosen paths.
// The first path segment is the repository name.
func New(log *slog.Logger, storage storage.Storage, metrics metrics.Metrics) Handler {
	return Handler{
		log:     log,
		storage: storage,
		metrics: metrics,
	}
}

// Handler serves raw files.
type Handler struct {
	log     *slog.Logger
	storage storage.Storage
	metrics metrics.Metrics
}

func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	key, err := parseKey(r.URL.Path)
	if err != nil {
		http.Error(w, "invalid path: expected /<repository>/<path> with segments containing only A-Z, a-z, 0-9, '.', '_', or '-'", http.StatusBadRequest)
		return
	}

	switch r.Method {
	case http.MethodGet:
		h.Get(w, r, key)
	case http.MethodHead:
		h.Head(w, r, key)
	case http.MethodPut:
		h.Put(w, r, key)
	default:
		http.Error(w, fmt.Sprintf("method %s not allowed", r.Method), http.StatusMethodNotAllowed)
	}
}

func (h Handler) Get(w http.ResponseWriter, r *http.Request, key string) {
	file, exists, err := h.storage.Get(r.Context(), key)
	if err != nil {
		h.log.Error("failed to get raw file", slog.String("key", key), slog.Any("error", err))
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	if !exists {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	defer file.Close()

	w.Header().Set("Content-Type", detectContentType(key))
	bytesDownloaded, err := io.Copy(w, file)
	if err != nil {
		h.log.Error("failed to serve raw file", slog.String("key", key), slog.Any("error", err))
		return
	}
	h.metrics.IncrementDownloadMetrics(r.Context(), "raw", bytesDownloaded)
}

func (h Handler) Head(w http.ResponseWriter, r *http.Request, key string) {
	size, exists, err := h.storage.Stat(r.Context(), key)
	if err != nil {
		h.log.Error("failed to stat raw file", slog.String("key", key), slog.Any("error", err))
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	if !exists {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", detectContentType(key))
	w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	w.WriteHeader(http.StatusOK)
}

func (h Handler) Put(w http.ResponseWriter, r *http.Request, key string) {
	defer r.Body.Close()

	f, err := h.storage.Put(r.Context(), key)
	if err != nil {
		h.log.Error("failed to create raw file", slog.String("key", key), slog.Any("error", err))
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	bytesWritten, err := io.Copy(f, r.Body)
	if err != nil {
		f.Close()
		h.log.Error("failed to write raw file", slog.String("key", key), slog.Any("error", err))
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	if err := f.Close(); err != nil {
		h.log.Error("failed to complete raw file upload", slog.String("key", key), slog.Any("error", err))
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	h.metrics.IncrementUploadMetrics(r.Context(), "raw", bytesWritten)
	w.WriteHeader(http.StatusOK)
}

var errInvalidPath = errors.New("invalid path")

var keyPattern = regexp.MustCompile(`^[A-Za-z0-9._/-]+$`)

func parseKey(requestPath string) (key string, err error) {
	key = strings.TrimPrefix(requestPath, "/")
	if !strings.Contains(key, "/") || !fs.ValidPath(key) || !keyPattern.MatchString(key) {
		return "", errInvalidPath
	}
	return key, nil
}

func detectContentType(key string) string {
	contentType := mime.TypeByExtension(path.Ext(key))
	if contentType == "" {
		return "application/octet-stream"
	}
	return contentType
}
