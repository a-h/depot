# ADR 0004: Netrc Authentication

## Status

Accepted

## Context

Depot authenticates requests with JWT tokens signed by SSH keys. Package managers cannot create these tokens, so users run `depot proxy`, which signs each request. The proxy must keep running, and it must be restarted every 24 hours because it does not renew its token.

Go, pip, uv, Nix, and curl read credentials from a netrc file and send them as HTTP Basic credentials. A netrc entry has a machine, a login, and a password.

The client chose the token expiry, and the server did not require one, so the holder of an authorized key could create a token that never expires. This did not matter while tokens only existed in the proxy's memory, but tokens written to a file can be copied.

## Decision

### Tokens as Basic passwords

The auth middleware accepts `Authorization: Basic` and verifies the password as a JWT. It ignores the login. Responses with a 401 status include `WWW-Authenticate: Basic realm="depot"`, because some clients only send credentials after a challenge.

### depot login

`depot login <url>` creates a token with the same key selection as `depot proxy`, and writes it to the netrc entry for the server's host name, with the login `depot`. It replaces the first existing entry for the host, or adds one before any `default` entry, because Go stops reading at the `default` entry. Other entries, comments, and macros are preserved. The file is `~/.netrc` unless `--netrc-file` or `NETRC` is set, resolved from `$HOME` in the same way as the clients that read it.

### depot enable and DEPOT_SERVER

`depot enable <url>` prints `export` commands that set `DEPOT_SERVER` and the environment variables that point Go, pip, uv, and npm at the server, for use with `eval "$(depot enable <url>)"`. It saves the previous value of each variable in a `DEPOT_PREVIOUS_` variable, and sets `DEPOT_ENABLED` so that running it twice does not overwrite the saved values. `depot disable` restores the saved values, and unsets variables that were not set before. The commands use `${VAR+x}` to distinguish unset variables from empty ones, which works in `sh`, `bash`, and `zsh`, but not `fish`. The `login`, `proxy`, and `push` commands read the server URL from `DEPOT_SERVER` when it is not passed as an argument. `depot nix push` adds `/nix` to the URL if it is missing, so that one value works for every command. The netrc file and `depot enable` are the documented default, and the proxy is the alternative for servers without HTTPS and for the `push` commands that do not read netrc files.

### Bounded token lifetime

The server requires an `exp` claim, and rejects tokens that expire more than 24 hours, plus one minute of allowed clock skew, after the request. Users run `depot login` again when a token expires. Expired tokens receive a 401 response that says the token has expired and how to create a new one, rather than the generic invalid token message.

### Determinate Nix

Determinate Nix sets `netrc-file` to `/nix/var/determinate/netrc`, which `determinate-nixd` generates from FlakeHub credentials and the files listed in `authentication.additionalNetrcSources`. Users write the token to a listed file. Testing showed that `determinate-nixd` merges the file only when it starts, so the daemon must be restarted after each `depot login`.

## Alternatives considered

- **Static API tokens in the auth file.** Tokens that do not expire suit CI, but they add a second kind of credential that operators must issue, store as hashes, and rotate. Reusing SSH-signed tokens keeps one credential model, and removing a key from the auth file still revokes every token it signed.
- **Longer token lifetimes.** A longer lifetime reduces how often users run `depot login`, but a copied token remains valid for longer.
- **A server-configurable lifetime.** A flag would let operators choose the trade-off, but 24 hours matches the existing proxy behavior, and a flag can be added later.
- **A netrc library.** `github.com/jdx/go-netrc`, the maintained fork of `github.com/bgentry/go-netrc`, adds new entries after the `default` entry, where Go does not read them. It also treats `machine` inside a `macdef` body as an entry, and panics on a file that ends with the `machine` keyword. The Go toolchain's parser is internal to `cmd/go`. Depot's `netrc` package only replaces or adds one entry, which needs a tokenizer that understands comments, macros, and `default`.
- **Replacing the proxy.** The proxy remains, because it keeps tokens out of files and supports npm, which does not read netrc files.
