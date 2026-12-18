# Authentication

By default, depot does not require authentication. You can restrict access using SSH public keys, which are used to issue short-lived JWT tokens.

The documentation pages never require authentication.

## Getting access

### 1. Create an SSH key

You can use an existing SSH key, or create one for depot:

```bash
ssh-keygen -t ed25519 -f ~/.ssh/depot -C "$(whoami)@$(hostname)"
```

RSA, ECDSA (P-256, P-384, P-521), and ed25519 keys are supported, from `~/.ssh` or from an SSH agent (including `gpg-agent`). FIDO2 security keys (`sk-ssh-ed25519@openssh.com`, `sk-ecdsa-sha2-nistp256@openssh.com`) and SSH certificates are not supported.

### 2. Send your public key to the depot operator

Send the contents of the public key file to the person who runs the depot server, and say whether you need read-only or read-write access:

```bash
cat ~/.ssh/depot.pub
```

Never share the private key (`~/.ssh/depot`).

### 3. Start the authenticated proxy

Package managers cannot create depot tokens, so `depot proxy` runs a local proxy that signs each request with your SSH key:

```bash
depot proxy {{.BaseURL}} -i ~/.ssh/depot
```

The proxy listens on `http://localhost:43407` by default. Use `--port` to choose another port, or `--port 0` for a random port.

If you open the proxy address in a browser, the documentation pages show commands that use the proxy address.

If the server uses a self-signed certificate, pass it to the proxy with `--ca-cert`. See [TLS](/docs/tls).

Without `-i`, the proxy uses the first supported key it finds, preferring agent keys over key files. If the private key file cannot be read, because it is encrypted or is held in an agent, the matching public key (`~/.ssh/depot.pub`) is used to select the key from the agent.

### 4. Point your tools at the proxy

Use the proxy address in place of the depot server address:

```bash
# Read packages.
export GOPROXY=http://localhost:43407/go
pip install --index-url http://localhost:43407/python/ requests
npm install --registry http://localhost:43407/npm express
nix build --option substituters http://localhost:43407/nix nixpkgs#hello
curl --fail --output app.tar.gz http://localhost:43407/raw/releases/v1.0.0/app.tar.gz

# Push packages (requires read-write access).
depot go push http://localhost:43407
depot python push http://localhost:43407
depot npm push http://localhost:43407
nix copy --to http://localhost:43407/nix nixpkgs#hello
```

`depot nix push` starts its own proxy, so it can push to the depot server directly:

```bash
depot nix push {{.BaseURL}}/nix -i ~/.ssh/depot --flake-refs nixpkgs#hello
```

## Token lifetime

Tokens are valid for 24 hours. `depot proxy` creates one token when it starts and does not renew it, so requests through a proxy that has been running for more than 24 hours fail with `401 Invalid authorization token`. Restart the proxy at least once a day.

`depot nix push` creates a new token each time it runs.

## Configuring the server

### Auth file format

Create a text file with one SSH public key per line:

```text
<permission> <key-type> <base64-key> <comment>
```

Where `<permission>` is `r` for read-only or `w` for read-write:

```text
w ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAI... admin@laptop
r ssh-rsa    AAAAB3NzaC1yc2EAAAADAQABAAABA... readonly@desktop
w ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAI... deploy@ci
```

You can source public keys directly from GitHub:

```bash
curl https://github.com/<username>.keys | sed 's/^/r /' >> auth.keys
```

### Authentication behavior

- If **any** key has read-only (`r`) permission, **all** package access requires authentication.
- If **only** write (`w`) keys are configured, only uploads require authentication.
- If no auth file is provided, no authentication is required.
- The documentation pages never require authentication.

### Starting the server with authentication

```bash
depot serve --auth-file auth.keys
```

The server reads the auth file at startup. Restart the server after changing it.

The `--private-key` flag is not related to authentication. It sets the key that signs Nix narinfo files. See [Nix Binary Cache](/docs/nix).
