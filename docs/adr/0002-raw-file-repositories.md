# ADR 0002: Raw File Repositories

## Status

Accepted

## Context

Depot serves Go, Nix, NPM, and Python packages. Air-gapped environments also need files that are not packages in any of these ecosystems, such as release archives, installers, and configuration manifests. Nexus Repository Manager provides this through "raw hosted" repositories, where a client uploads any file with `PUT` and downloads it with `GET` at a path of its choosing.

## Decision

Add a raw format, mounted at `/raw/`.

### URL structure

Files are addressed as `/raw/<repository>/<path>`. The first segment is the repository name, which groups unrelated files, for example `/raw/releases/v1.0.0/app.tar.gz` and `/raw/manifests/project.json`. A repository is created implicitly by the first upload to it. There is no repository configuration, so all repositories share the existing read and write permissions enforced by the auth middleware.

### Path validation

Every segment must be non-empty, must not be `.` or `..`, and must contain only `[A-Za-z0-9._-]`. Requests that do not meet these rules receive a 400 response. This prevents path traversal in the filesystem backend and keeps S3 keys predictable, at the cost of rejecting some file names that Nexus accepts, such as names containing spaces.

### Storage

Files are stored in a dedicated `storage.Storage` with the `raw` prefix, created in the same way as the other formats, so both the filesystem and S3 backends work. The storage key is `<repository>/<path>`. Reads and writes go through `loggedstorage`, so they are recorded in the access log.

### No database

The other formats use the database for metadata that their protocols must serve, such as Go version lists, narinfo files, and NPM and PyPI package indexes. The web UI does not read the database. Raw files have no metadata beyond their content, and the content type is derived from the file extension, so the raw format does not use the database.

## Alternatives considered

### Configure repositories explicitly

Nexus requires each raw repository to be created before use. Depot has no per-repository permissions, so explicit configuration would add an administration step without adding access control.

### A `depot raw push` command for directory trees

A CLI command that walks a directory and uploads each file would support recursive uploads. It was left out to keep the change small, and because a recursive download would also need a listing endpoint.

### An S3-compatible API

A subset of the S3 API (GetObject, HeadObject, PutObject, ListObjectsV2, and multipart upload) would let clients use `aws s3 sync` and `rclone` for recursive uploads and downloads. S3 clients sign requests with SigV4, which needs a shared secret, and Depot's auth file contains only SSH public keys. Multipart upload is required, because the AWS CLI uses it for files over 8 MB by default.

### An SFTP server

An SSH server with an SFTP subsystem would authenticate with the keys in the auth file directly, and supports `scp -r` (OpenSSH 9.0 and later use SFTP), `sftp`, and `rclone`. It needs a second listen port, a persistent host key, a `List` method on `storage.Storage`, and adapters between SFTP's offset-based reads and writes and the sequential `storage.Storage` streams. It may be added later for recursive transfers.

## Consequences

- Clients upload files with `curl --upload-file` and download them with `curl` or any HTTP client. There is no recursive upload or download.
- An upload that fails part way through, for example because the client disconnects, leaves a truncated file, as it does for the other formats.
- File names are restricted to `[A-Za-z0-9._-]` in each segment.
- There is no listing or delete endpoint.
