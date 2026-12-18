package globals

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNewRoundTripper(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("failed to generate key: %v", err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "depot test CA"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		IsCA:         true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("failed to create certificate: %v", err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("failed to parse certificate: %v", err)
	}

	dir := t.TempDir()
	caPath := filepath.Join(dir, "ca.pem")
	if err = os.WriteFile(caPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatalf("failed to write CA file: %v", err)
	}
	emptyPath := filepath.Join(dir, "empty.pem")
	if err = os.WriteFile(emptyPath, []byte("not a certificate"), 0o600); err != nil {
		t.Fatalf("failed to write empty file: %v", err)
	}

	expectedPool, err := x509.SystemCertPool()
	if err != nil {
		t.Fatalf("failed to load system pool: %v", err)
	}
	expectedPool.AddCert(cert)

	tests := []struct {
		name             string
		globals          Globals
		expectedPool     *x509.CertPool
		expectedInsecure bool
		expectErr        bool
	}{
		{name: "without a CA file, the system roots are used", globals: Globals{}, expectedPool: nil},
		{name: "a CA file is trusted in addition to the system roots", globals: Globals{CACert: caPath}, expectedPool: expectedPool},
		{name: "certificate verification can be skipped", globals: Globals{InsecureSkipVerify: true}, expectedInsecure: true},
		{name: "a missing CA file is an error", globals: Globals{CACert: filepath.Join(dir, "missing.pem")}, expectErr: true},
		{name: "a CA file without certificates is an error", globals: Globals{CACert: emptyPath}, expectErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rt, err := tt.globals.NewRoundTripper()
			if tt.expectErr {
				if err == nil {
					t.Fatal("expected an error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			tlsConfig := rt.(*http.Transport).TLSClientConfig
			if !tlsConfig.RootCAs.Equal(tt.expectedPool) {
				t.Error("root CA pool does not match the expected pool")
			}
			if tlsConfig.InsecureSkipVerify != tt.expectedInsecure {
				t.Errorf("got InsecureSkipVerify %v, expected %v", tlsConfig.InsecureSkipVerify, tt.expectedInsecure)
			}
		})
	}
}
