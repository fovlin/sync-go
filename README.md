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

There is no index file and no full file list is ever built. The client sends its
name and deletion flag in a short plaintext handshake, then the session is
encrypted with AES-GCM using a key derived from that client's token.

When the client's `delete` is enabled, the session starts with a streaming check:
the client walks its directory and asks the server about each path one by one,
deleting the ones the server no longer has.

Then the server walks its directory one file at a time. For each file it sends
`info {path, mtime, size}`; the client replies `decide` with `ok` when its local
file matches (no hash computed), or with its SHA-256 hash when the file is
missing or its size/seconds-level mtime differs. The server hashes only those
candidates: equal hashes produce a `touch` command that aligns the local mtime,
different hashes produce a `file` transfer. After writing a file the client uses
`os.Chtimes`, so stable files are skipped on the next round. The walk ends with
`done`.

Both sides stream one file per exchange, so memory use does not grow with the
number of files. Ignore patterns should match on both sides.

## License

GNU General Public License v3. See [LICENSE](LICENSE).
