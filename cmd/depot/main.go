package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/a-h/depot/accesslog"
	"github.com/a-h/depot/auth"
	"github.com/a-h/depot/cmd/globals"
	gocmd "github.com/a-h/depot/gomod/cmd"
	gomoddb "github.com/a-h/depot/gomod/db"
	"github.com/a-h/depot/loggedstorage"
	"github.com/a-h/depot/metrics"
	depotmetrics "github.com/a-h/depot/metrics"
	nixcmd "github.com/a-h/depot/nix/cmd"
	nixdb "github.com/a-h/depot/nix/db"
	"github.com/a-h/depot/nix/push"
	npmcmd "github.com/a-h/depot/npm/cmd"
	npmdb "github.com/a-h/depot/npm/db"
	pythoncmd "github.com/a-h/depot/python/cmd"
	pythondb "github.com/a-h/depot/python/db"
	"github.com/a-h/depot/storage"

	"github.com/a-h/depot/routes"
	"github.com/a-h/depot/store"
	"github.com/alecthomas/kong"
	"github.com/nix-community/go-nix/pkg/narinfo/signature"
)

type CLI struct {
	globals.Globals
	Version VersionCmd          `cmd:"" help:"Show version information"`
	Serve   ServeCmd            `cmd:"" help:"Start the depot server"`
	Proxy   ProxyCmd            `cmd:"" help:"Proxy requests to a remote depot with authentication"`
	Go      gocmd.GoCmd         `cmd:"go" help:"Go module management commands"`
	Nix     nixcmd.NixCmd       `cmd:"" help:"Nix package management commands"`
	NPM     npmcmd.NPMCmd       `cmd:"" help:"NPM package management commands"`
	Python  pythoncmd.PythonCmd `cmd:"" help:"Python package management commands"`
}

var Version = "dev"

type VersionCmd struct{}

func (cmd *VersionCmd) Run(globals *globals.Globals) error {
	fmt.Printf("%s", Version)
	return nil
}

const storePermissionHelp = `Please specify a writable directory using the --store-path flag or DEPOT_STORE_PATH environment variable.

In Docker, mount a host directory and pass it as the store path:

    docker run -v /path/on/host:/store ghcr.io/a-h/depot:latest serve --store-path /store

In Kubernetes, create a PersistentVolumeClaim and a Deployment that mounts it:

    apiVersion: v1
    kind: PersistentVolumeClaim
    metadata:
      name: depot-store
    spec:
      accessModes:
        - ReadWriteOnce
      resources:
        requests:
          storage: 10Gi
    ---
    apiVersion: apps/v1
    kind: Deployment
    metadata:
      name: depot
    spec:
      replicas: 1
      selector:
        matchLabels:
          app: depot
      template:
        metadata:
          labels:
            app: depot
        spec:
          containers:
          - name: depot
            image: ghcr.io/a-h/depot:latest
            env:
            - name: DEPOT_STORE_PATH
              value: /depot-store
            volumeMounts:
            - name: store
              mountPath: /depot-store
          volumes:
          - name: store
            persistentVolumeClaim:
              claimName: depot-store`

type S3Flags struct {
	Bucket          string `help:"S3 bucket name (required when storage-type=s3)" env:"DEPOT_S3_BUCKET"`
	Region          string `help:"S3 region" default:"us-east-1" env:"DEPOT_S3_REGION"`
	Endpoint        string `help:"S3 endpoint URL (for MinIO/custom endpoints)" env:"DEPOT_S3_ENDPOINT"`
	AccessKeyID     string `help:"S3 access key ID (uses IAM role if not set)" env:"DEPOT_S3_ACCESS_KEY_ID"`
	SecretAccessKey string `help:"S3 secret access key (uses IAM role if not set)" env:"DEPOT_S3_SECRET_ACCESS_KEY"`
	ForcePathStyle  bool   `help:"Use path-style S3 URLs (required for MinIO)" env:"DEPOT_S3_FORCE_PATH_STYLE"`
}

type ServeCmd struct {
	DatabaseType      string  `help:"Choice of database (sqlite, rqlite or postgres)" default:"sqlite" enum:"sqlite,rqlite,postgres" env:"DEPOT_DATABASE_TYPE"`
	DatabaseURL       string  `help:"Database connection URL" default:"" env:"DEPOT_DATABASE_URL"`
	ListenAddr        string  `help:"Address to listen on" default:":8080" env:"DEPOT_LISTEN_ADDR"`
	TLSCert           string  `help:"Path to a PEM TLS certificate file, which enables HTTPS (requires --tls-key)" env:"DEPOT_TLS_CERT"`
	TLSKey            string  `help:"Path to a PEM TLS private key file (requires --tls-cert)" env:"DEPOT_TLS_KEY"`
	MetricsListenAddr string  `help:"Address for metrics endpoint" default:":9090" env:"DEPOT_METRICS_LISTEN_ADDR"`
	StorePath         string  `help:"Path to file store" default:"" env:"DEPOT_STORE_PATH"`
	BaseURL           string  `help:"Public base URL of this depot instance (e.g. https://depot.example.com)" env:"DEPOT_BASE_URL"`
	AuthFile          string  `help:"Path to SSH public keys auth file (format: r/w ssh-key comment)" env:"DEPOT_AUTH_FILE"`
	PrivateKey        string  `help:"Path to private key file for signing narinfo files" env:"DEPOT_PRIVATE_KEY"`
	StorageType       string  `help:"Storage backend type (fs or s3)" default:"fs" enum:"fs,s3" env:"DEPOT_STORAGE_TYPE"`
	S3                S3Flags `embed:"" prefix:"s3-"`
}

func (cmd *ServeCmd) Run(globals *globals.Globals) error {
	opts := &slog.HandlerOptions{}
	if globals.Verbose {
		opts.Level = slog.LevelDebug
	}
	log := slog.New(slog.NewJSONHandler(os.Stderr, opts))

	if (cmd.TLSCert == "") != (cmd.TLSKey == "") {
		return fmt.Errorf("--tls-cert and --tls-key must be set together")
	}
	var tlsConfig *tls.Config
	if cmd.TLSCert != "" {
		cert, err := tls.LoadX509KeyPair(cmd.TLSCert, cmd.TLSKey)
		if err != nil {
			return fmt.Errorf("failed to load TLS certificate: %w", err)
		}
		tlsConfig = &tls.Config{Certificates: []tls.Certificate{cert}}
	}

	switch cmd.StorageType {
	case "s3":
		if cmd.S3.Bucket == "" {
			return fmt.Errorf("--s3-bucket must also be set when --storage-type=s3")
		}
	case "fs":
		if cmd.StorePath == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return fmt.Errorf("failed to get user home directory: %w", err)
			}
			cmd.StorePath = filepath.Join(home, "depot-store")
		}
		if err := os.MkdirAll(cmd.StorePath, 0755); err != nil {
			if os.IsPermission(err) {
				return fmt.Errorf("failed to create store directory %q: permission denied.\n\n%s", cmd.StorePath, storePermissionHelp)
			}
			return fmt.Errorf("failed to create store directory: %w", err)
		}
	default:
		return fmt.Errorf("unknown storage type: %q - expected 'fs' or 's3'", cmd.StorageType)
	}

	if cmd.DatabaseURL == "" {
		cmd.DatabaseURL = fmt.Sprintf("file:%s?cache=shared&mode=rwc&_busy_timeout=5000&_txlock=immediate&_journal_mode=DELETE", filepath.Join(cmd.StorePath, "depot.db"))
	}

	// Create a new store.
	store, closer, err := store.New(context.Background(), cmd.DatabaseType, cmd.DatabaseURL)
	if err != nil {
		log.Error("failed to connect to database", slog.String("error", err.Error()))
		return fmt.Errorf("failed to connect to database: %w", err)
	}
	defer closer()

	// Load authentication configuration if provided.
	var authConfig *auth.AuthConfig
	if cmd.AuthFile != "" {
		authConfig, err = auth.LoadAuthConfig(cmd.AuthFile)
		if err != nil {
			return fmt.Errorf("failed to load auth config: %w", err)
		}
		log.Info("loaded authentication configuration", slog.String("authFile", cmd.AuthFile), slog.Int("keys", len(authConfig.Keys)), slog.Bool("requireAuthForRead", authConfig.RequireAuthForRead))
	}

	// Load private key for signing if provided.
	var privateKey *signature.SecretKey
	if cmd.PrivateKey != "" {
		keyData, err := os.ReadFile(cmd.PrivateKey)
		if err != nil {
			return err
		}
		key, err := signature.LoadSecretKey(string(keyData))
		if err != nil {
			return err
		}
		privateKey = &key
		log.Info("loaded private key for signing", slog.String("key", key.ToPublicKey().String()))
	}

	// Create HTTP server.
	metrics, err := depotmetrics.New()
	if err != nil {
		return fmt.Errorf("failed to initialize metrics: %w", err)
	}

	go func() {
		if err := depotmetrics.ListenAndServe(cmd.MetricsListenAddr); err != nil {
			log.Error("metrics server exited", slog.String("addr", cmd.MetricsListenAddr), slog.String("error", err.Error()))
		}
	}()

	// Create logged storage to track usage metrics.
	al := accesslog.New(store)
	sctx := context.Background()
	goStorage, goStorageShutdown, goStorageErr := cmd.createStorage(sctx, log, "go", al, metrics)
	nixStorage, nixStorageShutdown, nixStorageErr := cmd.createStorage(sctx, log, "nix", al, metrics)
	npmStorage, npmStorageShutdown, npmStorageErr := cmd.createStorage(sctx, log, "npm", al, metrics)
	pythonStorage, pythonStorageShutdown, pythonStorageErr := cmd.createStorage(sctx, log, "python", al, metrics)
	rawStorage, rawStorageShutdown, rawStorageErr := cmd.createStorage(sctx, log, "raw", al, metrics)
	if err = errors.Join(goStorageErr, nixStorageErr, npmStorageErr, pythonStorageErr, rawStorageErr); err != nil {
		return err
	}

	var pythonBaseURL string
	if cmd.BaseURL != "" {
		pythonBaseURL = strings.TrimSuffix(cmd.BaseURL, "/") + "/python"
	}

	cfg := routes.HandlerConfig{
		GoMod: routes.PackageHandlerConfig[*gomoddb.DB]{DB: gomoddb.New(store), Storage: goStorage},
		Nix: routes.NixHandlerConfig{
			PackageHandlerConfig: routes.PackageHandlerConfig[*nixdb.DB]{DB: nixdb.New(store), Storage: nixStorage},
			PrivateKey:           privateKey,
		},
		NPM: routes.NPMHandlerConfig{
			PackageHandlerConfig: routes.PackageHandlerConfig[*npmdb.DB]{DB: npmdb.New(store), Storage: npmStorage},
			BaseURL:              cmd.BaseURL,
		},
		Python: routes.PythonHandlerConfig{
			PackageHandlerConfig: routes.PackageHandlerConfig[*pythondb.DB]{DB: pythondb.New(store), Storage: pythonStorage},
			BaseURL:              pythonBaseURL,
		},
		Raw: routes.RawHandlerConfig{
			Storage: rawStorage,
		},
	}
	handler, err := routes.New(log, cfg, authConfig, metrics)
	if err != nil {
		return fmt.Errorf("failed to create HTTP handler: %w", err)
	}
	s := http.Server{
		Addr:      cmd.ListenAddr,
		Handler:   handler,
		TLSConfig: tlsConfig,
	}
	log.Info("starting server", slog.String("addr", cmd.ListenAddr), slog.String("metricsAddr", cmd.MetricsListenAddr), slog.String("storePath", cmd.StorePath), slog.Bool("tls", tlsConfig != nil))
	if tlsConfig != nil {
		err = s.ListenAndServeTLS("", "")
	} else {
		err = s.ListenAndServe()
	}
	log.Debug("server exited", slog.String("error", err.Error()))
	log.Debug("waiting 30s for storage to finish processing events")
	storageShutdowns := []func(timeout time.Duration) error{goStorageShutdown, nixStorageShutdown, npmStorageShutdown, pythonStorageShutdown, rawStorageShutdown}
	shutdownErrs := make([]error, len(storageShutdowns))
	var wg sync.WaitGroup
	for i, shutdown := range storageShutdowns {
		wg.Go(func() {
			shutdownErrs[i] = shutdown(30 * time.Second)
		})
	}
	wg.Wait()
	if shutdownErr := errors.Join(shutdownErrs...); shutdownErr != nil {
		log.Error("failed to shut down storage", slog.Any("error", shutdownErr))
	}
	log.Info("server shutdown complete")
	return err
}

func (cmd *ServeCmd) createStorage(ctx context.Context, log *slog.Logger, prefix string, al *accesslog.AccessLog, m metrics.Metrics) (s storage.Storage, shutdown func(timeout time.Duration) error, err error) {
	var baseStorage storage.Storage
	switch cmd.StorageType {
	case "s3":
		baseStorage, err = storage.NewS3(ctx, storage.S3Config{
			Bucket:          cmd.S3.Bucket,
			Prefix:          prefix + "/",
			Region:          cmd.S3.Region,
			Endpoint:        cmd.S3.Endpoint,
			AccessKeyID:     cmd.S3.AccessKeyID,
			SecretAccessKey: cmd.S3.SecretAccessKey,
			ForcePathStyle:  cmd.S3.ForcePathStyle,
		})
		if err != nil {
			return nil, nil, fmt.Errorf("failed to create s3 storage: %w", err)
		}
	case "fs":
		baseStorage = storage.NewFileSystem(filepath.Join(cmd.StorePath, prefix))
	default:
		return nil, nil, fmt.Errorf("unknown storage type %q", cmd.StorageType)
	}

	// Wrap the base storage with logging and metrics.
	s, shutdown = loggedstorage.New(ctx, log, baseStorage, al, m)
	return s, shutdown, nil
}

type ProxyCmd struct {
	Target   string `arg:"" help:"Target cache URL to proxy to"`
	Port     int    `help:"Port to listen on (0 for random port)" default:"43407"`
	Identity string `help:"Path to the SSH key to authenticate with" short:"i" env:"DEPOT_IDENTITY"`
}

func (cmd *ProxyCmd) Run(globals *globals.Globals) error {
	opts := &slog.HandlerOptions{}
	if globals.Verbose {
		opts.Level = slog.LevelDebug
	}
	log := slog.New(slog.NewJSONHandler(os.Stderr, opts))

	ctx, stop := globals.NewContext()
	defer stop()

	rt, err := globals.NewRoundTripper()
	if err != nil {
		return err
	}
	return push.RunProxy(ctx, log, cmd.Target, cmd.Port, rt, cmd.Identity)
}

func main() {
	cli := CLI{
		Globals: globals.Globals{},
	}

	ctx := kong.Parse(&cli,
		kong.Name("depot"),
		kong.Description("Serve Go, Nix, NPM, and Python packages, and raw files"),
		kong.UsageOnError(),
		kong.ConfigureHelp(kong.HelpOptions{
			Compact: true,
		}),
	)
	err := ctx.Run(&cli.Globals)
	ctx.FatalIfErrorf(err)
}
