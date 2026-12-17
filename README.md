# sync-go

Server-to-client file sync over a self-contained encrypted TCP tunnel. The server
and the client are the same binary; the shape of the config decides which one runs.

## Build

```
go build -o sync-go .
```

`./build.sh` builds the release targets.

## Run

```
sync-go -c config/sync.json [--now]
```

A JSON **array** config starts the server (listening on `127.0.0.1:7280`); a JSON
**object** config starts the client. The client connects every `interval` and
downloads changed files, then closes the connection. Without `--now` the first
sync waits one full interval. The server never starts a sync on its own.

## Client config

```
config/sync.json
```

| Field | Description |
| --- | --- |
| `name` | Client identity; must match a server entry |
| `addr` | Server address (default: `127.0.0.1`) |
| `port` | Server port (default: `7280`) |
| `dir` | Destination directory (default: `data`) |
| `token` | Shared secret for this client (required) |
| `interval` | Duration string such as `30s`, `5m`, `1h` (default: `30m`) |
| `ignore` | Glob patterns relative to `dir`, e.g. `*.tmp`, `logs/**` |
| `delete` | When true, local files missing from the server are deleted |

## Server config

```
config/server.json
```

An array of entries, one per client. `name` selects the source directory; each
client gets its own root and its own token.

```
[
  {
    "name": "laptop",
    "dir": "data/laptop",
    "token": "laptop-secret",
    "ignore": ["*.tmp", "logs/**"]
  }
]
```

| Field | Description |
| --- | --- |
| `name` | Client identity (required, unique) |
| `dir` | Source directory for this client (required) |
| `token` | Token for this client (required) |
| `ignore` | Glob patterns relative to `dir` |

Relative dirs resolve against the directory containing the config file.

## How sync works

There is no index file. The client sends its name in a short plaintext handshake,
then the session is encrypted with AES-GCM using a key derived from that client's
token.

Each round the server sends the current file list (path, mtime, size). The client
compares it with its own files: a missing file, a size mismatch or an mtime
mismatch (seconds) is a candidate. Both sides then exchange SHA-256 hashes only
for those candidates; equal hashes just confirm no transfer, different ones are
downloaded. After each download the client sets the local mtime to the server's
value with `os.Chtimes`, so stable files are skipped on the next round.

A local file absent from the server's list is deleted only when the client's
`delete` is enabled. Ignore patterns should match on both sides.

## License

GNU General Public License v3. See [LICENSE](LICENSE).
