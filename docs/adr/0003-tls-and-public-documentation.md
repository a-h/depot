# ADR 0003: TLS and Public Documentation

## Status

Accepted

## Context

When any auth file key has read-only permission, the auth middleware requires a token for every request. The documentation web UI was mounted on the same mux, so browsers received a 401 response for every page, including the page that explains how to authenticate. Browsers cannot create the SSH-signed JWT tokens that depot uses, so the only way to read the documentation was through `depot proxy`.

Depot only served plain HTTP, so deployments that needed HTTPS had to place a TLS-terminating proxy in front of it. Deployments in private networks often use self-signed certificates or a private certificate authority. The CLI only offered `--insecure-skip-verify` to connect to these servers, which disables verification and exposes tokens to anyone on the network path.

## Decision

### Public documentation

Mount the documentation handler outside the auth middleware. Only the package routes (`/go/`, `/nix/`, `/npm/`, `/python/`, and `/raw/`) require authentication. The documentation is embedded in the binary and contains no package data.

### TLS on the server

Add `--tls-cert` and `--tls-key` to `depot serve`. When both are set, the server loads the key pair at startup and serves HTTPS with `http.Server.ListenAndServeTLS`. Setting only one is an error. Loading the key pair at startup, rather than passing the file names to `ListenAndServeTLS`, reports a bad certificate before the server opens its database and storage.

### Trusting a private certificate authority

Add a global `--ca-cert` flag that takes a PEM file. The certificates in the file are added to the system certificate pool, so public certificates remain trusted. Every command that connects to a depot server uses the same transport, so the flag applies to `proxy` and to every `push` command.

## Alternatives considered

- **A login flow for browsers.** This would add sessions or cookies and a login page to serve documentation that contains no sensitive data.
- **Exempting the documentation paths inside the auth middleware.** This puts routing knowledge in the middleware. Mounting the documentation outside it keeps the middleware unaware of routes.
- **Relying on `SSL_CERT_FILE`.** Go reads this variable on Linux but not on macOS, where it uses the system keychain, so it does not work for every user of the CLI.
- **Reloading the certificate when the file changes.** This supports certificate rotation without a restart, but adds file watching. Restarting the server after renewal is acceptable for now.
