package main

const helpText = `sync-go - server-to-client file sync over an encrypted TCP tunnel

Usage:
  sync-go [options]           Start in the background
  sync-go run [options]       Run in the foreground
  sync-go stop [options]      Stop the daemon for this config
  sync-go reload [options]    Restart the daemon for this config

Options:
  -c, --config <file>  Configuration file (default: config/sync.json)
      --now            Run the first sync immediately instead of waiting one interval
  -v, --version        Print the version and exit
  -h, --help           Print this help and exit

The config is an object with a process-level role ("client" or "server") and an
items array. A missing config is created by an interactive wizard. The current
directory is the workspace: lock.pid and logs/ live there.
Servers listen on 127.0.0.1:7280 and map each client name to its own directory;
clients connect every interval and download changed files.
`
