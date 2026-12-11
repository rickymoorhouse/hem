# HEM (Go) - HTTP Endpoint Monitor

A Go reimplementation of the [Python hemApp](../README.md) HTTP endpoint
monitor, fully compatible with the same `hem.yaml` configuration files,
discovery plugins and metrics backends.

## Building

    make                # native build -> bin/hem, embedding the git version
    make build-all      # cross-compile every supported platform -> bin/
    make build-darwin-arm64
    make build-linux-amd64
    make build-linux-arm64
    make test           # runs the test suite
    make vet            # runs go vet

Cross-compiled builds are static binaries (CGO_ENABLED=0), so the Linux
binaries run in any container or distro (including scratch images). Or
with plain go:

    cd golang
    go build -o hem ./cmd/hem
    go test ./...

## Command line syntax

    Usage: hem [OPTIONS]

    Options:
      --version          Show the version and exit.
      -v, --verbose      Verbose mode, multiple -v options increase verbosity.
      -t, --threads      Accepted for compatibility; tests always run concurrently.
      -c, --config PATH  Specifies an alternative config file
      --help             Show this message and exit.

By default hem will use a config file called hem.yaml in the current
directory, `$HEM_CONFIG`, or /etc/hem.yaml (in that priority order when a
`--config` option is given), unless one is specified with the `--config`
option.

## Compatibility with the Python implementation

The Go version supports the same configuration sections and drivers:

- **settings** - `frequency` (seconds between runs, default 30)
- **metrics** - `console`, `graphite`, `kafka` and `prometheus` drivers
- **tests** - path, secure, verify, method, timeout, expected, in_body,
  certificate (mTLS keypair, unencrypted, cert+key in one file), headers,
  auth (JWT) and hosts/discovery
- **discovery** - `dns`, `file` and `consul` drivers, with per-test
  discovery sections merged over the top-level defaults

Behavioural details that are replicated faithfully:

- Synthetic status codes: 522 (timeout), 526 (SSL error), 444 (connection
  error) and 600 (in_body mismatch)
- Metric names: `<test>.<host>.result|success.count|failure.count|time|roundtrip|size`
  plus `hem.elapsed.<test>` and `hem.elapsed.loop`
  (see the sanitisation quirk noted below)
- Redirects are not followed (`allow_redirects=False`)
- `{VAR}` in host parameters is expanded from the environment
- Host list entries can be strings or objects with `host`/`metric` keys
- Graphite plaintext protocol metrics sent over TCP, buffered until `store`
- Prometheus gauges for `result` metrics and histograms for the rest,
  served on the configured port (default 8000)
- Consul discovery via `http://<server>:8500/v1/catalog/service/<name>`
  (an optional `port` key can override the default 8500)
- File discovery supports lists of strings, lists of objects and keyed
  objects, with `key` and `enabled_key` options
- Missing config exits with code 2 and a `No config found in ...` message
- Exit code 1 when interrupted (e.g. Ctrl-C while sleeping between runs)

### Quirks replicated (unusual, but not bugs)

- **Inconsistent metric name sanitisation**: dots in the host/metric
  segment are replaced with underscores (so graphite sees
  `homepage.127_0_0_1:8080.result` rather than spurious metric path
  levels), but the test name in `hem.elapsed.<test>` is **not** escaped,
  and other characters such as `:` are left as-is. The Go port reproduces
  this exactly, so existing graphite dashboards and prometheus queries
  keep working unchanged.
- **JWT replaces all request headers**: JWT auth sets the headers to
  exactly `Authorization: Bearer ...`, discarding the default User-Agent
  and any `headers:` configured for the test, rather than adding the
  auth header alongside them. Replicated as-is (see `hem/jwt.go`).

### Bugs replicated from the Python implementation

These are genuine defects in the Python code, deliberately reproduced in
the Go port so that behaviour (and observable output) is identical. They
are called out here so nobody mistakes them for Go port bugs:

1. **`User-Agent` placeholder never substituted** - the Python code
   builds the header as `{"User-Agent": "Hem {}" + __version__}`, clearly
   intending to format the version into the string, but `.format()` is
   only ever applied to the URL, never the header. hem therefore sends
   `User-Agent: Hem {}<version>` with a literal `{}` in it. The Go port
   sends exactly the same (see `NewCheck` in `hem/check.go`, and
   `TestCheckUserAgent` which asserts it).
2. **`print(host_object)` debug output in file discovery** - the Python
   file discovery driver contains a leftover debug `print()` that dumps
   every host entry to stdout on every discovery run. The Go port
   reproduces it (see `discoverFileHosts` in `hem/discovery_file.go`),
   so a line per discovered host appears on stdout.

### Deliberate divergences (documented, all safe)

- Tests always run concurrently (the Python `-t/--threads` flag selected
  an identical code path, so it is accepted but has no extra effect)
- Config `tests` are iterated in alphabetical order for determinism
- Unknown metrics/discovery types fall back to console/empty instead of
  crashing with a traceback
- Python's `logging.yaml` dictConfig file is not supported; use `-v`/`-vv`
