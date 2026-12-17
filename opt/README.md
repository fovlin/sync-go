# opt

A POSIX-style command-line option parser for Go.

The standard `flag` package follows a `-flag value` convention that feels awkward if you spend your day in a Unix shell: short options have to be spelled out, `-abc` cannot be combined, and long options need separate registration. `opt` was built for exactly those irritations — it lets you write `-v`, `--verbose`, `-abc`, and `--key=value`, the same way you type any other command in a terminal.

## Features

- **Short and long options** — `-v` and `--verbose` can bind to the same variable, registered in one call
- **Combinable short options** — `-abc` is the same as `-a -b -c`
- **`--key=value` support** — equals-form long options are handled directly
- **Boolean switches never swallow arguments** — the token after `-v` is never mistaken for its value; it goes to `Args`
- **Boolean switches can trigger functions** — `BoolFunc` binds an option to an action
- **`--` ends option parsing** — everything after it is a positional argument
- **Typed values** — `int`, `uint` and `float64` options parse their own text
- **`Seen` reports what was given** — distinguish "not passed" from "passed an empty value"
- **Independent parsers** — every `Parser` owns its option table, so one process can parse global options, subcommand options and REPL commands without shared state
- **Zero dependencies** — standard library only

## Install

```bash
go get github.com/fovlin/opt
```

## Quick start

```go
package main

import (
	"fmt"
	"os"

	"github.com/fovlin/opt"
)

func main() {
	var (
		verbose bool
		output  string
		name    string
	)

	opt.BoolSwitch(&verbose, "v", "verbose")
	opt.StringVar(&output, "o", "output", "out.bin")
	opt.StringVar(&name, "", "name", "") // long option only
	opt.BoolFunc("h", "help", func() {
		fmt.Println("usage: app [-v] [-o dir] [--name n] files...")
		os.Exit(0)
	})

	if err := opt.Parse(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	fmt.Println("verbose:", verbose)
	fmt.Println("output :", output)
	fmt.Println("name   :", name)
	fmt.Println("args   :", opt.Args())
}
```

```bash
$ app -v -o dist --name demo a.txt b.txt
verbose: true
output : dist
name   : demo
args   : [a.txt b.txt]
```

`Parse` clears the package-level registrations after a successful run, so the
same program can register and parse again later. `Args` and `Seen` still
describe the arguments that were just parsed.

## Independent parsers

For a different argument list, a REPL, subcommands, or any code that parses
more than once at the same time, keep a parser per table:

```go
parser := opt.New()
parser.StringVar(&port, "p", "port", "8080")
parser.BoolSwitch(&noOpen, "", "no-open")

if err := parser.Parse(args); err != nil { ... }
fmt.Println(parser.Args())
```

## API

### Parsers

| Function | Description |
| --- | --- |
| `New() *Parser` | Create an independent, reusable option table |

### Registration

Every function below is a method on `*Parser`; the package-level functions of
the same name delegate to the shared default parser.

| Function | Description |
| --- | --- |
| `StringVar(&v, short, long, def)` | Register a string option with both short and long names |
| `ShortStringVar(&v, name, def)` | Register a short string option only (`-n`) |
| `LongStringVar(&v, name, def)` | Register a long string option only (`--name`) |
| `BoolSwitch(&v, short, long)` | Register a boolean switch with both short and long names |
| `ShortBoolSwitch(&v, name)` | Register a short boolean switch only (`-n`) |
| `LongBoolSwitch(&v, name)` | Register a long boolean switch only (`--name`) |
| `BoolFunc(short, long, fn)` | Register a boolean switch that calls `fn` when set |
| `IntVar(&v, short, long, def)` | Register an `int` option |
| `UintVar(&v, short, long, def)` | Register a `uint` option |
| `Float64Var(&v, short, long, def)` | Register a `float64` option |

### Parsing

| Function | Description |
| --- | --- |
| `(*Parser).Parse(args []string) error` | Parse the arguments after the program name |
| `(*Parser).Args() []string` | Positional arguments from the last successful parse |
| `(*Parser).Seen(name string) bool` | Whether a spelling such as `--port` or `-p` was given |
| `Parse() error` | Parse `os.Args` with the default parser; registrations are cleared afterwards |
| `Args() []string` | Positional arguments of the default parser |
| `Seen(name string) bool` | Whether a spelling was given to the default parser |
| `ParseLine(line string) []string` | Split a command line with quotes and escapes |

### Variables

| Variable | Description |
| --- | --- |
| `Options` | Option table of the default parser (`map[string]Value`), cleared by `Parse` |

## Differences from the standard `flag` package

Switch if these help; otherwise there is no reason to migrate:

| Behavior | `flag` | `opt` |
| --- | --- | --- |
| Combinable short options | No | Yes, `-abc` |
| Short / long names | Registered separately | Both in one call |
| `--key=value` | Yes | Yes |
| `--flag=false` | Yes | Yes |
| Single `-` | Treated as an argument | Treated as an argument |
| Function-style switch | Build it yourself | `BoolFunc` |

## Design notes

A few deliberate trade-offs, documented here so they are not mistaken for oversights:

- **Two ways to parse.** The package-level functions share one default parser and `Parse` clears it afterwards, which keeps the original single-command usage working. A `Parser` keeps its table across calls; use one when several option tables are parsed in the same process.
- **Boolean switches take no separate argument.** A bare switch is passed to `Set` as `true`; an equals form such as `--flag=false` is parsed as a boolean and never consumes the next argument.
- **`--` is a hard separator.** Later tokens are never inspected, even if they look like options.
- **Typed values parse themselves.** `--count many` fails during `Parse` with the option name attached, and the variable keeps its previous value. `int`, `uint` and `float64` ship today; other types can be added when a caller needs them.
- **`Seen` is per parse.** It records the spellings used in the last successful `Parse`, which lets callers tell an unset option from one given an empty value.
- **The program name is not parsed.** `Parse` expects the arguments after the executable path, and the package-level `Parse()` scans `os.Args[1:]`, so the executable path never leaks into `Args`.
- **Unknown options are an error.** No silent ignoring — a typo fails loudly instead of looking like it worked.
- **A missing value is an error.** `--port` at the end of the argument list fails instead of being dropped.

## License

See the LICENSE file in this repository.
