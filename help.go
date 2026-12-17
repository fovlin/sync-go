package main

const helpText = `sync-go - server-to-client file sync over an encrypted TCP tunnel

Usage:
  sync-go [options]

Options:
  -c, --config <file>  Configuration file (default: config/sync.json)
      --now            Run the first sync immediately instead of waiting one interval
  -v, --version        Print the version and exit
  -h, --help           Print this help and exit

The role comes from the "role" field in the configuration: "server" listens
for clients, "client" connects on every interval and downloads changed files.
`
