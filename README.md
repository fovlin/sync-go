# sync-go

Server-to-client file sync over a self-contained encrypted TCP tunnel. Server and
client are the same binary; one process runs every item in the config file.

## Build

```
go build -o sync-go .
```

`./build.sh` builds the release targets.

## Run

```
sync-go [-c config/sync.json] [--now]           # background
sync-go run [-c config/sync.json] [--now]       # foreground
sync-go stop [-c config/sync.json]              # stop the daemon
sync-go reload [-c config/sync.json] [--now]    # restart with the current config
```

If the config file does not exist, an interactive wizard creates it.

By default the process forks into the background and prints its PID and log path.
Use `run` to keep it in the foreground. `stop` signals the daemon; `reload`
stops it and starts it again so config changes take effect.

The current directory is the workspace: its single instance lock and PID live in
`./lock.pid`, and daemon output goes to `logs/YYYY-MM-DD.log`. A second start on
the same day writes `logs/YYYY-MM-DD-1.log`, then `-2.log`, and so on. A workspace
runs at most one process; a stale `lock.pid` is harmless because the lock port
decides whether an instance is running.

## Configuration

The config is one object with a process-level `role` and an `items` array. All
items share the role; each item is an independent config.

Client config (`config/sync.json`):

```json
{
  "role": "client",
  "items": [
    {
      "name": "laptop",
      "addr": "127.0.0.1",
      "port": 7280,
      "dir": "data",
      "token": "laptop-secret",
      "interval": "30m",
      "ignore": ["*.tmp", "logs/**"],
      "delete": false
    }
  ]
}
```

Server config (`config/server.json`): `addr` and `port` are process-level and
decide where the single listener binds; the client items keep their own `addr`
and `port` for connecting.

```json
{
  "role": "server",
  "addr": "0.0.0.0",
  "port": 12080,
  "items": [
    {
      "name": "laptop",
      "dir": "data/laptop",
      "token": "laptop-secret",
      "ignore": ["*.tmp", "logs/**"]
    }
  ]
}
```

Defaults are `127.0.0.1:7280` when omitted.

Client item fields:

| Field | Description |
| --- | --- |
| `name` | Client identity; must match a server item |
| `addr` | Server address (default: `127.0.0.1`) |
| `port` | Server port (default: `7280`) |
| `dir` | Destination directory (default: `data`) |
| `token` | Shared secret for this client (required) |
| `interval` | Duration such as `30s`, `5m`, `1h` (default: `30m`) |
| `ignore` | Glob patterns relative to `dir`, e.g. `*.tmp`, `logs/**` |
| `delete` | When true, local files missing from the server are deleted |

Server item fields:

| Field | Description |
| --- | --- |
| `name` | Client identity; selects the source directory (required, unique) |
| `dir` | Source directory for this client (required) |
| `token` | Token for this client (required) |
| `ignore` | Glob patterns relative to `dir` |

Relative directories resolve against the directory containing the config file.

Without `--now` the first sync waits one full interval; the server never starts a
sync on its own.

## How sync works

There is no index file and no full file list is built. The client sends its name
and deletion flag in a short plaintext handshake, then the session is encrypted
with AES-GCM using a key derived from that client's token.

When the client's `delete` is enabled, the session starts with a streaming check:
the client walks its directory and asks the server about each path one by one,
deleting the ones the server no longer has.

Then the server walks its directory one file at a time. For each file it sends
`info {path, mtime, size}`; the client replies `decide` with `ok` when its local
file matches (no hash computed), or with its SHA-256 hash when the file is missing
or its size/seconds-level mtime differs. The server hashes only those candidates:
equal hashes produce a `touch` command that aligns the local mtime, different
hashes produce a `file` transfer. After writing a file the client uses
`os.Chtimes`, so stable files are skipped on the next round. The walk ends with
`done`.

Both sides stream one file per exchange, so memory use does not grow with the
number of files. Ignore patterns should match on both sides.

## License

GNU General Public License v3. See [LICENSE](LICENSE).
