# TLS

Depot can serve HTTPS, and the `depot` CLI can trust certificates issued by a private certificate authority.

## Serving HTTPS

Pass a PEM certificate and private key to serve HTTPS:

```bash
depot serve --tls-cert depot.crt --tls-key depot.key
```

The flags can also be set with `DEPOT_TLS_CERT` and `DEPOT_TLS_KEY`. The server reads the certificate at startup, so restart it after renewing the certificate.

To create a self-signed certificate, set the subject alternative names to the host names and IP addresses that clients use to reach the server:

```bash
openssl req -x509 -newkey rsa:2048 -nodes -days 365 \
  -subj "/CN=depot.example.com" \
  -addext "subjectAltName=DNS:depot.example.com,IP:192.0.2.10" \
  -keyout depot.key -out depot.crt
```

## Trusting a private certificate authority

If the server uses a self-signed certificate, or one issued by a private certificate authority, pass the certificate to the `depot` CLI with `--ca-cert` (or `DEPOT_CA_CERT`). The certificates in the file are trusted in addition to the system roots:

```bash
depot --ca-cert depot.crt proxy {{.BaseURL}}
depot --ca-cert depot.crt nix push {{.BaseURL}}/nix --flake-refs nixpkgs#hello
```

Package managers that use `depot proxy` connect to it over plain HTTP on localhost, so they do not need to trust the certificate. See [Authentication](/docs/auth).

`--insecure-skip-verify` disables certificate verification entirely. Prefer `--ca-cert`, because skipping verification allows anyone on the network path to intercept requests and tokens.
