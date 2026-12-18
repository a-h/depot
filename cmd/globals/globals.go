package globals

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// Globals holds flags that apply to all commands.
type Globals struct {
	Verbose            bool          `help:"Enable verbose logging" short:"v" default:"false"`
	InsecureSkipVerify bool          `help:"Skip TLS certificate verification (insecure)" default:"false"`
	CACert             string        `help:"Path to a PEM file of CA certificates to trust in addition to the system roots" env:"DEPOT_CA_CERT"`
	Timeout            time.Duration `help:"Timeout for individual HTTP requests" default:"15m"`
}

// NewRoundTripper returns a transport configured with the global flags. It
// clones http.DefaultTransport so connection-pool settings are preserved.
func (g *Globals) NewRoundTripper() (rt http.RoundTripper, err error) {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.ResponseHeaderTimeout = g.Timeout
	t.TLSClientConfig = &tls.Config{InsecureSkipVerify: g.InsecureSkipVerify} //nolint:gosec
	if g.CACert != "" {
		t.TLSClientConfig.RootCAs, err = loadCertPool(g.CACert)
		if err != nil {
			return nil, err
		}
	}
	return t, nil
}

// NewHTTPClient returns an HTTP client configured with the global flags.
func (g *Globals) NewHTTPClient() (client *http.Client, err error) {
	rt, err := g.NewRoundTripper()
	if err != nil {
		return nil, err
	}
	return &http.Client{Timeout: g.Timeout, Transport: rt}, nil
}

// NewContext returns a context that is cancelled when the process receives an
// interrupt or termination signal, and a function to release the signal handler.
func (g *Globals) NewContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

func loadCertPool(path string) (pool *x509.CertPool, err error) {
	pem, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read CA certificate file: %w", err)
	}
	pool, err = x509.SystemCertPool()
	if err != nil {
		return nil, fmt.Errorf("failed to load system certificate pool: %w", err)
	}
	if !pool.AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("no PEM certificates found in CA certificate file %q", path)
	}
	return pool, nil
}
