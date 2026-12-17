# sync-go

Server-to-client file sync over a self-contained encrypted TCP tunnel. The server
and the client are the same binary; the `role` field in the config decides which
one runs.

## Build

```
go build -o sync-go .
```

`./build.sh` builds the release targets.

## Run

```
sync-go -c config/sync.json [--now]
```

The client connects every `interval` and downloads changed files, then closes the
connection. Without `--now` the first sync waits one full interval. The server
only listens; it never starts a sync on its own.

Use one config per machine with the same `token` and `addr`/`port`: set `role` to
`server` on the machine holding the files, and `role` to `client` with a unique
`name` on each machine receiving them.

## Configuration

```
config/sync.json
```

| Field | Description |
| --- | --- |
| `role` | `server` or `client` (default: `client`) |
| `name` | Client identity; required for `client`, used for the server-side index |
| `addr` | Server listens here, client connects here (default: `127.0.0.1`) |
| `port` | TCP port (default: `7280`) |
| `dir` | Source directory on the server, destination directory on the client (default: `data`) |
| `token` | Shared secret; the AES key is derived from it (required) |
| `interval` | Duration string such as `30s`, `5m`, `1h` (default: `30m`; client only) |
| `ignore` | Glob patterns relative to `dir`, e.g. `*.tmp`, `logs/**` |
| `delete` | Server: send delete commands when its files disappear; client: apply them |

## How sync works

Both sides keep their own index of `path -> mtime` and never exchange it:

- server: `$XDG_DATA_HOME/sync-go/index/<name>.json` (one file per client)
- client: `$XDG_DATA_HOME/sync-go/index.json`

On Linux the base directory is `~/.local/share/sync-go`; on macOS and Windows the
corresponding application data directory is used.

Each round the client connects, both sides compare their own files with their own
index and exchange only the changed paths and their SHA-256 hashes. Equal hashes
just refresh the indexes; different hashes (or a missing file) transfer the file
from server to client. Indexes are saved only after a successful round, so a
failed transfer is retried next time. A file missing from the server is reported
every round while it stays missing; the client applies the deletion only when its
own `delete` is enabled, and the server never drops the entry from its index.

All frames are encrypted with AES-GCM using a key derived from `token`; a wrong
token fails authentication on the first frame.

## License

GNU General Public License v3. See [LICENSE](LICENSE).
