# github.com/a-h/depot

Storage for Go, Nix, NPM, and Python packages, and raw files.

## Features

- **Read access**: Serve NAR files and narinfo metadata from your local Nix store
- **Upload support**: Accept uploads of compressed NAR files (.nar, .nar.xz, .nar.gz, .nar.bz2) and narinfo metadata via HTTP PUT
- **SSH Authentication**: JWT-based authentication using SSH public keys with read/write permissions
- **Proxy & Push**: Built-in proxy and push commands for authenticated access to remote caches
- **Compression support**: Automatic decompression of uploaded NAR files
- **NAR processing**: Uses go-nix library for proper NAR file parsing and extraction
- **Logging**: Structured JSON logging with configurable verbosity
- **Storage backends**: Filesystem or S3-compatible storage (AWS S3, SeaweedFS, GCP Cloud Storage)
- **Kubernetes deployment**: See `./k8s` for example Kubernetes manifests.

## Nix usage

### 1. Generate a signing key (for narinfo signatures)

```bash
nix key generate-secret --key-name local-depot-1 > signing.key
```

The `--key-name` can be any identifier you choose (e.g., `mycompany-cache`, `home-cache-1`). The `-1` suffix is a convention for key versioning. Use the same key name consistently when configuring clients to trust your cache.

### 2. Start the server (no authentication)

```bash
depot serve --private-key signing.key --verbose
```

### 3. Configure Nix to trust the cache

Extract the public key from your signing key, or fetch the public key from the Nix cache info handler (`http://localhost:8080/nix/nix-cache-info`).

```bash
# Convert the private key to public key
nix key convert-secret-to-public < signing.key
# Output: local-depot-1:public-key-base64...
```

Add the public key to your Nix configuration to trust signatures from your cache. Replace `local-depot-1:public-key-base64...` with the actual output from the command above:

```bash
# Option 1: Add to ~/.config/nix/nix.conf
echo "trusted-public-keys = cache.nixos.org-1:6NCHdD59X431o0gWypbMrAURkbJ16ZPMQFGspcDShjY= local-depot-1:public-key-base64..." >> ~/.config/nix/nix.conf

# Option 2: Add to /etc/nix/nix.conf (system-wide, requires sudo)
sudo sh -c 'echo "trusted-public-keys = cache.nixos.org-1:6NCHdD59X431o0gWypbMrAURkbJ16ZPMQFGspcDShjY= local-depot-1:public-key-base64..." >> /etc/nix/nix.conf'

# Option 3: Use flags when running nix commands
nix build --option trusted-public-keys "cache.nixos.org-1:6NCHdD59X431o0gWypbMrAURkbJ16ZPMQFGspcDShjY= local-depot-1:public-key-base64..." --option substituters "http://localhost:8080/nix https://cache.nixos.org" nixpkgs#sl
```

Add your depot as a substituter:

```bash
# Add to nix.conf (depot first, then official cache as fallback)
echo "substituters = http://localhost:8080/nix https://cache.nixos.org" >> ~/.config/nix/nix.conf

# Or use the --option flag
nix build --option substituters "http://localhost:8080/nix https://cache.nixos.org" nixpkgs#sl
```

Note: The order matters - Nix checks substituters sequentially. List your depot first for faster lookups, with the official cache as a fallback.

### 4. Start the server with SSH authentication

Create an auth file with SSH public keys:

```bash
# auth.keys - format: permission ssh-keytype base64key comment
w ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAABA... user@laptop
r ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAABA... user@desktop
```

Then start the server:

```bash
depot serve --auth-file auth.keys --private-key signing.key --verbose
```

### 5. Push to a remote cache

```bash
# Push a flake reference
depot nix push https://my-cache.example.com/nix --flake-refs github:NixOS/nixpkgs#sl

# Push store paths
depot nix push https://my-cache.example.com/nix --store-paths /nix/store/abc123...

# Push from stdin
echo "/nix/store/abc123..." | depot nix push https://my-cache.example.com/nix --stdin
```

Or push using `nix copy` - see `push-without-tools` for complete push examples.

```bash
nix copy --to https://my-cache.example.com/nix nixpkgs#sl
```

## Go usage

### 1. Save Go modules

```bash
# Save specific modules.
depot go save golang.org/x/text@v0.21.0 rsc.io/quote@v1.5.2

# Save all dependencies from a go.mod file.
depot go save ./go.mod
```

This saves modules and their transitive dependencies to `.depot-storage/go`. Each module's `.info`, `.mod`, and `.zip` files are fetched from `proxy.golang.org`.

### 2. Push Go modules to depot

```bash
depot go push http://localhost:8080
```

### 3. Configure the Go toolchain

```bash
# Point GOPROXY at your depot server.
export GOPROXY=http://localhost:8080/go,direct
export GONOSUMDB='*'

# Or configure persistently.
go env -w GOPROXY=http://localhost:8080/go,direct
go env -w GONOSUMDB='*'
```

In an air-gapped environment, omit `,direct` so that Go does not attempt to fall back to direct fetching:

```bash
export GOPROXY=http://localhost:8080/go
```

`GONOSUMDB='*'` disables checksum database lookups for every module, because the checksum database is unreachable in an air-gapped environment.

Then use Go as normal:

```bash
go mod download
go build ./...
```

## NPM usage

### 1. Download packages from NPM

```bash
depot npm save express
```

This will create a `.depot-storage` in the current directory containing the NPM package tarballs and metadata.

### 2. Push the NPM packages to depot

```bash
depot npm push http://localhost:8080
```

### 3. Use the packages

```bash
npm install --registry http://localhost:8080 express
```

## Python usage

### 1. Download packages from PyPI

```bash
# Download specific packages.
depot python save "requests>=2.0.0" "flask==2.3.0"

# Download from a requirements.txt file.
depot python save --stdin < requirements.txt

# Or pipe a list of packages.
echo "requests>=2.0.0" | depot python save --stdin
```

This will create a `.depot-storage/python` directory containing the Python package files and metadata.

The save command supports standard Python package specifiers:

- `package==1.0.0` - Exact version
- `package>=1.0.0` - Minimum version
- `package>=1.0.0,<2.0.0` - Version range
- `package~=1.4.2` - Compatible release

### 2. Push the Python packages to depot

```bash
depot python push http://localhost:8080
```

### 3. Use the packages with pip

```bash
# Install from your depot.
pip install --index-url http://localhost:8080/python/simple/ requests

# Use as an additional package index.
pip install --extra-index-url http://localhost:8080/python/simple/ requests

# In requirements.txt, use:
# --index-url http://localhost:8080/python/simple/
# requests>=2.0.0
```

Or configure pip permanently in `pip.conf` or `~/.pip/pip.conf`:

```ini
[global]
index-url = http://localhost:8080/python/simple/
```

## Raw file usage

Raw repositories store any file at a path chosen by the client. Files are addressed as `/raw/<repository>/<path>`. The first path segment is the repository name, and a repository is created by the first upload to it.

Each path segment must contain only `A-Z`, `a-z`, `0-9`, `.`, `_`, and `-`, and must not be empty, `.`, or `..`. Other paths receive a 400 response.

### 1. Upload a file

```bash
curl --fail --upload-file app.tar.gz http://localhost:8080/raw/releases/v1.0.0/app.tar.gz
curl --fail --upload-file project.json http://localhost:8080/raw/manifests/project.json
```

`--fail` makes `curl` exit with a non-zero status when the server returns an HTTP error, such as 400 or 401, instead of exiting with status 0.

Uploading to an existing path replaces the file.

If authentication is enabled, uploads require a key with write permission. Use `depot proxy` to authenticate requests.

### 2. Download a file

```bash
curl --fail --output app.tar.gz http://localhost:8080/raw/releases/v1.0.0/app.tar.gz
```

With `--fail`, a missing file makes `curl` exit with a non-zero status instead of saving the 404 error message to `app.tar.gz`.

The `Content-Type` header is set from the file extension, with `application/octet-stream` as the fallback. Missing files receive a 404 response.

## Authentication

The server supports SSH key-based authentication using JWT tokens. Authentication is configured via a text file containing SSH public keys with permission levels.

### Auth File Format

Each line in the auth file has the format:

```text
<permission> <ssh-keytype> <base64-key> <comment>
```

Where:

- `permission`: `r` for read-only, `w` for read-write
- `ssh-keytype`: SSH key type (e.g., `ssh-rsa`, `ssh-ed25519`)
- `base64-key`: The base64-encoded public key
- `comment`: Optional comment

Example auth file:

```text
w ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAABAQC... admin@laptop
r ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAABAQD... readonly@desktop
w ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAI... deploy@ci
```

You can fetch public SSH keys from a Github username, by adding `.keys`, e.g. <https://github.com/$GITHUB_USERNAME.keys>

### Supported Key Types

RSA, ECDSA (P-256, P-384, P-521) and ed25519 keys are supported, from `~/.ssh` or from an SSH agent (including `gpg-agent`).

FIDO2 security keys (`sk-ssh-ed25519@openssh.com`, `sk-ecdsa-sha2-nistp256@openssh.com`) and SSH certificates are not supported, because their signatures cannot be verified as JWT signatures.

### Choosing a Key

By default, the `login`, `proxy`, and `nix push` commands use the first supported key they find, preferring agent keys over key files. Use `-i` / `--identity` (or `DEPOT_IDENTITY`) to choose a key, in the same way as `ssh -i`:

```bash
depot proxy https://my-cache.example.com -i ~/.ssh/id_ed25519
depot nix push https://my-cache.example.com/nix -i ~/.ssh/id_ed25519 --flake-refs github:NixOS/nixpkgs#sl
```

If the private key file cannot be read, because it is encrypted or is held in an agent, the matching public key (`~/.ssh/id_ed25519.pub`) is used to select the key from the agent.

### Choosing a Server

The `login`, `proxy`, and `push` commands take the depot server URL as an argument, or from the `DEPOT_SERVER` environment variable. `depot enable` prints shell commands that set `DEPOT_SERVER`, and point Go, pip, uv, and npm at the server:

```bash
eval "$(depot enable https://my-cache.example.com)"
depot login -i ~/.ssh/id_ed25519
depot go push
depot nix push --flake-refs github:NixOS/nixpkgs#sl
```

`depot nix push` adds `/nix` to the server URL if it does not end with `/nix`.

`eval "$(depot disable)"` restores the values the variables had before `depot enable`, and unsets the ones that were not set.

### Authentication Behavior

- If **any** key has read-only (`r`) permission, **all** access requires authentication
- If **only** write (`w`) keys are configured, only uploads require authentication
- If **no** auth file is provided, no authentication is required
- The documentation pages never require authentication

### Using the Proxy

The `depot proxy` command creates an authenticated proxy to a remote cache:

```bash
# Start proxy on default port (43407)
depot proxy https://my-cache.example.com

# Start proxy on random port
depot proxy https://my-cache.example.com --port 0

# Then use nix commands through the proxy
nix copy --to http://localhost:43407/nix nixpkgs#sl
```

### Creating a Key

Create a key with `ssh-keygen`, then send the public key to the depot operator to add to the auth file:

```bash
ssh-keygen -t ed25519 -f ~/.ssh/depot -C "$(whoami)@$(hostname)"
cat ~/.ssh/depot.pub
```

### Using a netrc File

The `depot login` command writes a token to `~/.netrc` (or the file set by `--netrc-file` or `NETRC`), replacing any earlier token for the same server. Go, pip, uv, Nix, and curl read netrc files, so they can use the server without a proxy:

```bash
depot login https://my-cache.example.com -i ~/.ssh/id_ed25519
export GOPROXY=https://my-cache.example.com/go
```

Clients send the token as the password of an HTTP Basic `Authorization` header, so only use a netrc file with a server that uses HTTPS. Go only sends netrc credentials over HTTPS. Nix reads `/etc/nix/netrc` by default, see the `netrc-file` option. Determinate Nix generates its netrc file, so add the file that `depot login` writes to `authentication.additionalNetrcSources` in `/etc/determinate/config.json`, and restart `determinate-nixd` after each login.

### Token Lifetime

Tokens are valid for 24 hours, and the server rejects tokens that expire more than 24 hours after the request. `depot proxy` creates one token when it starts and does not renew it. When a token expires, the server responds with `401 Token expired, run depot login or restart depot proxy to create a new token`. `depot nix push` creates a new token each time it runs.

### Supported Upload Formats

The server supports uploading NAR files in multiple compression formats:

- `.nar` - Uncompressed NAR files
- `.nar.xz` - XZ-compressed NAR files (most common with Nix)
- `.nar.gz` - Gzip-compressed NAR files  
- `.nar.bz2` - Bzip2-compressed NAR files

The server automatically detects the compression format from the URL and decompresses the content before processing.

## TLS

### Serving HTTPS

Pass a PEM certificate and private key to serve HTTPS. The flags can also be set with `DEPOT_TLS_CERT` and `DEPOT_TLS_KEY`:

```bash
depot serve --tls-cert depot.crt --tls-key depot.key
```

The server reads the certificate at startup, so restart it after renewing the certificate.

To create a self-signed certificate:

```bash
openssl req -x509 -newkey rsa:2048 -nodes -days 365 \
  -subj "/CN=depot.example.com" \
  -addext "subjectAltName=DNS:depot.example.com" \
  -keyout depot.key -out depot.crt
```

### Trusting a Private Certificate Authority

Use `--ca-cert` (or `DEPOT_CA_CERT`) to trust a self-signed certificate, or one issued by a private certificate authority, in addition to the system roots. It applies to every CLI command that connects to a depot server:

```bash
depot --ca-cert depot.crt proxy https://depot.example.com
```

`--insecure-skip-verify` disables certificate verification entirely. Prefer `--ca-cert`.

## S3 Storage Configuration

Start server with S3 storage backend:

```bash
# Using AWS S3 with IAM role (EC2/ECS/Fargate).
depot serve \
  --storage-type=s3 \
  --s3-bucket=my-depot-bucket \
  --s3-region=us-east-1 \
  --database-url=postgres://user:pass@host/db

# Using SeaweedFS with explicit credentials.
depot serve \
  --storage-type=s3 \
  --s3-bucket=depot \
  --s3-region=us-east-1 \
  --s3-endpoint=http://localhost:8333 \
  --s3-access-key-id=testkey \
  --s3-secret-access-key=testsecret \
  --s3-force-path-style=true \
  --database-url=sqlite:///tmp/depot.db

# Environment variables can also be used.
export DEPOT_STORAGE_TYPE=s3
export DEPOT_S3_BUCKET=my-depot-bucket
export DEPOT_S3_REGION=us-east-1
depot serve
```

S3 configuration options:

- `--storage-type`: Set to `s3` for S3 storage
- `--s3-bucket`: S3 bucket name (required)
- `--s3-region`: AWS region (default: us-east-1)
- `--s3-endpoint`: Custom endpoint for self-hosted S3-compatible storage
- `--s3-access-key-id`: Access key (uses IAM if not set)
- `--s3-secret-access-key`: Secret key (uses IAM if not set)
- `--s3-force-path-style`: Use path-style URLs (required for SeaweedFS and similar)

## Tasks

### build

```bash
go build -o depot ./cmd/depot
```

### run

```bash
go run ./cmd/depot
```

### serve

```bash
go run ./cmd/depot serve --store-path=$HOME/depot-store --verbose
```

### nix-build

```bash
nix build
```

### nix-run

```bash
nix run
```

### nix-develop

```bash
nix develop
```

### docker-build

```bash
nix build .#docker-image
```

### docker-load

The build output is a script that streams the image to stdout. Run it and pipe the output into a local Docker daemon with `docker load`.

```bash
docker rmi ghcr.io/a-h/depot:latest || true
./result | docker load
```

### microk8s-load

```bash
./result | microk8s ctr image import -
```

### docker-run

```bash
mkdir -p ${HOME}/depot-store
docker run --rm -v ${HOME}/depot-store:/depot-store -p 8080:8080 ghcr.io/a-h/depot:latest
```

### push-store-path

Push a store path to the binary cache. If authentication is enabled, use the `proxy` command to proxy with authentication.

```bash
nix copy --to http://localhost:8080/nix `nix eval github:NixOS/nixpkgs/8cd5ce828d5d1d16feff37340171a98fc3bf6526#sl --raw` --refresh
```

### push-sample-packages

Push a couple of Go modules, NPM packages, Python packages, and Nix packages.

```bash
export DEPOT_URL=http://localhost:8080

# Save and push Go modules.
go run ./cmd/depot go save rsc.io/quote@v1.5.2
go run ./cmd/depot go push $DEPOT_URL

# Save and push NPM packages.
go run ./cmd/depot npm save express lodash
go run ./cmd/depot npm push $DEPOT_URL

# Save and push Python packages.
go run ./cmd/depot python save "requests>=2.0.0" "flask==2.3.0"
go run ./cmd/depot python push $DEPOT_URL

# Push Nix packages.
go run ./cmd/depot nix push $DEPOT_URL/nix --flake-refs nixpkgs#hello
go run ./cmd/depot nix push $DEPOT_URL/nix --flake-refs nixpkgs#jq
```

### download-sample-packages

Download a couple of Go modules, NPM packages, Python packages, and Nix packages from depot.

```bash
export DEPOT_URL=http://localhost:8080
export DEPOT_GO_URL=$DEPOT_URL/go
export DEPOT_NPM_URL=$DEPOT_URL/npm
export DEPOT_PYTHON_URL=$DEPOT_URL/python/simple/
export DEPOT_NIX_URL=$DEPOT_URL/nix
export DOWNLOAD_DIR=$(mktemp -d)

echo "Downloading artifacts to $DOWNLOAD_DIR"

# Download Go modules from depot.
GOPROXY=$DEPOT_GO_URL GONOSUMDB='*' go mod download rsc.io/quote@v1.5.2

# Download NPM packages from depot.
npm pack --registry $DEPOT_NPM_URL --pack-destination $DOWNLOAD_DIR express lodash

# Download Python packages from depot.
python -m pip download --dest $DOWNLOAD_DIR --index-url $DEPOT_PYTHON_URL requests flask

# Download Nix packages from depot.
nix build \
  --no-link \
  --option substituters "$DEPOT_NIX_URL https://cache.nixos.org" \
  nixpkgs#hello nixpkgs#jq
```

### store-list

```bash
nix store ls --store http://localhost:8080 --recursive /nix/store/4h86fqf4nl9l4dqj8sjvqfw0f9x22wpg-sl-5.05
```

### test

Run all tests including integration tests:

```bash
go test ./... -v -coverprofile=coverage.out -timeout 5m
```

### test-s3-integration

```bash
go test ./storage -v -run TestS3Storage
```

### test-coverage-summary

Show coverage summary:

```bash
go tool cover -func=coverage.out | grep total
```

### sqlite-find

Warning: this may damage the running db.

```bash
sqlite3 -header -column "file:$HOME/depot-store/depot.db?ro=1" "SELECT key from kv;"
```

### push-without-tools

```bash
export FLAKE=github:NixOS/nixpkgs/8cd5ce828d5d1d16feff37340171a98fc3bf6526
export   PKG=github:NixOS/nixpkgs/8cd5ce828d5d1d16feff37340171a98fc3bf6526#sl

# Copy flake input and source to the store.
nix flake archive --to http://localhost:8080/nix $FLAKE --refresh

# Copy the sl package of the flake, and it derivation.
nix copy --to 'http://localhost:8080/nix' $PKG --refresh
nix copy --derivation --to 'http://localhost:8080/nix' $PKG --refresh

# Copy realised paths of inputs to the derivation so that we can build it on the remote.
nix copy --to http://localhost:8080/nix $(
  nix-store --realise $(
    nix derivation show "$PKG" | jq -r '.[].inputDrvs | keys[]'
  )
)
```

## Notes

If you're hosting Depot on Docker or Kubernetes, you may encounter SQLite disk I/O errors due to filesystem restrictions. If you see an error like this:

```text
sqlite: step: disk I/O error
```

This is because SSHFS (Rancher Desktop's default), 9fs and other network filesystems do not support file locking, which SQLite requires. To resolve this, you can use a volume that supports file locking, such as a local disk or a network filesystem that supports it. Disabling WAL with the `&_journal_mode=DELETE` SQLite connection string can also resolve the issue.
