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

### 3. Log in

`depot login` creates a token signed by your SSH key, and writes it to `~/.netrc`, replacing any earlier token for the same server. Go, pip, uv, Nix, and curl read credentials from netrc files:

```bash
depot login {{.BaseURL}} -i ~/.ssh/depot
```

Use `--netrc-file` or the `NETRC` environment variable to write to another file.

Clients send the token as the password of an HTTP Basic `Authorization` header, so only use a netrc file with a depot server that uses HTTPS. Go only sends netrc credentials over HTTPS. If the server uses plain HTTP, use the proxy described in "Using the proxy" below.

Without `-i`, depot uses the first supported key it finds, preferring agent keys over key files. If the private key file cannot be read, because it is encrypted or is held in an agent, the matching public key (`~/.ssh/depot.pub`) is used to select the key from the agent.

### 4. Configure your tools

`depot enable` prints shell commands that set `DEPOT_SERVER`, and point Go, pip, uv, and npm at the server:

```bash
eval "$(depot enable {{.BaseURL}})"
```

Add the line to your shell profile to keep the settings. With `DEPOT_SERVER` set, you can omit the server URL from `depot login`, `depot proxy`, and the `push` commands.

`depot disable` prints shell commands that restore the values the variables had before `depot enable`, and unset the ones that were not set:

```bash
eval "$(depot disable)"
```

The commands work in `sh`, `bash`, and `zsh`.

Then use your tools as usual:

```bash
go mod download
pip install requests
curl --netrc --fail --output app.tar.gz {{.BaseURL}}/raw/releases/v1.0.0/app.tar.gz
```

### Nix

Nix reads the file set by the `netrc-file` option, which defaults to `/etc/nix/netrc`. On a multi-user installation, the Nix daemon downloads from substituters, so write the token to the daemon's netrc file:

```bash
sudo --preserve-env=SSH_AUTH_SOCK depot login {{.BaseURL}} -i ~/.ssh/depot --netrc-file /etc/nix/netrc
nix build --option substituters {{.BaseURL}}/nix nixpkgs#hello
```

Run `nix config show netrc-file` to see which file your installation reads.

#### Determinate Nix

Determinate Nix reads `/nix/var/determinate/netrc`, which `determinate-nixd` generates, so changes to it are overwritten. Write the token to another file, and add it to `authentication.additionalNetrcSources` in `/etc/determinate/config.json`:

```json
{
  "authentication": {
    "additionalNetrcSources": ["/etc/determinate/netrc.custom"]
  }
}
```

`determinate-nixd` does not start if a listed file is missing, or if a machine appears in more than one netrc source, so remove the file from `config.json` before you delete it.

`determinate-nixd` only reads the file when it starts, so restart it after each `depot login`. Restarting the daemon stops running builds.

Setting `netrc-file` in `NIX_CONFIG` or `nix.custom.conf` does not work for substituters. The daemon ignores a `netrc-file` set by a user that is not in `trusted-users`, and `/etc/nix/nix.conf` sets `netrc-file` after it includes `nix.custom.conf`.

```bash
sudo --preserve-env=SSH_AUTH_SOCK depot login {{.BaseURL}} -i ~/.ssh/depot --netrc-file /etc/determinate/netrc.custom
# macOS.
sudo launchctl kickstart -k system/systems.determinate.nix-daemon
# Linux.
sudo systemctl restart nix-daemon
```

### NPM

npm does not read netrc files. Copy the password from the depot entry in `~/.netrc` to `~/.npmrc`:

```text
//depot.example.com/npm/:_authToken=<token>
```

## Using the proxy

`depot proxy` runs a local proxy that signs each request with your SSH key, so no token is written to disk. Use it when the depot server does not use HTTPS, or to push packages with `depot go push`, `depot python push`, and `depot npm push`, which do not read netrc files:

```bash
depot proxy {{.BaseURL}} -i ~/.ssh/depot
```

The proxy listens on `http://localhost:43407` by default. Use `--port` to choose another port, or `--port 0` for a random port.

If you open the proxy address in a browser, the documentation pages show commands that use the proxy address.

If the server uses a self-signed certificate, pass it to the proxy with `--ca-cert`. See [TLS](/docs/tls).

Use the proxy address in place of the depot server address:

```bash
# Read packages.
eval "$(depot enable http://localhost:43407)"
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
depot nix push {{.BaseURL}} -i ~/.ssh/depot --flake-refs nixpkgs#hello
```

## Token lifetime

Tokens are valid for 24 hours. The server rejects tokens that expire more than 24 hours after the request.

When a token expires, requests fail with `401 Token expired, run depot login or restart depot proxy to create a new token`. Run `depot login` again, or restart `depot proxy`, which creates one token when it starts and does not renew it.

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
