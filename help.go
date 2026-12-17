package main

const helpText = `sync-go - server-to-client file sync over an encrypted TCP tunnel

Usage:
  sync-go [options]

Options:
  -c, --config <file>  Configuration file (default: config/sync.json)
      --now            Run the first sync immediately instead of waiting one interval
  -v, --version        Print the version and exit
  -h, --help           Print this help and exit

A JSON array config runs the server; a JSON object config runs the client. The
server listens on 127.0.0.1:7280 and maps each client name to its own directory.
The client connects every interval and downloads changed files.
`
