# Raw Files

Depot stores arbitrary files, such as release archives, installers, and manifests, at a path chosen by the client.

## Paths

Files are addressed as `{{.BaseURL}}/raw/<repository>/<path>`. The first path segment is the repository name, which groups related files. A repository is created by the first upload to it.

Each path segment must contain only `A-Z`, `a-z`, `0-9`, `.`, `_`, and `-`, and must not be empty, `.`, or `..`.

## Uploading files

```bash
curl --fail --upload-file app.tar.gz {{.BaseURL}}/raw/releases/v1.0.0/app.tar.gz
```

Uploading to an existing path replaces the file.

If authentication is enabled, uploads require a key with write permission. Use `depot proxy` to authenticate requests:

```bash
depot proxy {{.BaseURL}}
curl --fail --upload-file app.tar.gz http://localhost:43407/raw/releases/v1.0.0/app.tar.gz
```

## Downloading files

```bash
curl --fail --output app.tar.gz {{.BaseURL}}/raw/releases/v1.0.0/app.tar.gz
```

The `Content-Type` header is set from the file extension, with `application/octet-stream` as the fallback.

## Endpoint

```text
{{.BaseURL}}/raw
```
