# kCaddy

kCaddy manages Caddy-based redirectors. It is a single Go binary that provides:

- a **management server** with an embedded web **Console** (default `http://127.0.0.1:7770`),
- a **CLI** (`kcaddy`) to validate, build, and control your redirector configuration,
- a validated redirector `kcaddy.yaml` that is turned into a Caddyfile tree for [Caddy](https://caddyserver.com/),
- a Global Logger, signatures (allow/deny lists), and a live configuration editor in the Console.

> Status: public snapshot of an actively developed project. Repository: `https://github.com/3a9f6a8896/kcaddy2`.

## Install

Linux (amd64 or arm64), glibc 2.35 or newer. Caddy must be on `PATH` to run redirectors.

```sh
# release binary (checksum verified)
curl -fsSL https://raw.githubusercontent.com/3a9f6a8896/kcaddy2/main/install.sh | sh -s -- --yes
kcaddy version
```

Or download the `kcaddy_<version>_linux_<arch>.tar.gz` archive and `checksums.txt` from the
releases page, or build from a checkout (Go and gcc required):

```sh
sh ./install.sh            # installer from a checkout (binary or source mode)
go build -tags duckdb ./cmd/kcaddy
```

Then open `http://127.0.0.1:7770/` for the Console.

## Documentation

The user guide lives in [`docs/guide/`](docs/guide/README.md):
[Installation](docs/guide/01-installation.md), [Configuration](docs/guide/02-configuration.md),
[CLI reference](docs/guide/03-cli.md), [Concepts](docs/guide/06-concepts.md),
[Troubleshooting](docs/guide/07-troubleshooting.md). The Console also serves the guide under `/docs`.

## Develop

Only Go is needed to build and test this snapshot:

```sh
go build ./... && go test ./...
```

The web Console ships pre-built inside the binary (`app/interfaces/http/webui/dist`); its
sources are not part of this snapshot.

## Security

See [SECURITY.md](SECURITY.md). License: see [LICENSE](LICENSE).
