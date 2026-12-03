# kCaddy User Guide

kCaddy manages Caddy-based redirectors: a management server with a web Console, a CLI, and a validated configuration for your redirector sites.

## Pages

1. [Installation](01-installation.md) - install, upgrade, uninstall, and the task list.
2. [Configuration](02-configuration.md) - the two `kcaddy.yaml` files, environment variables, defaults.
3. [CLI reference](03-cli.md) - commands, flags, exit codes.
4. Web Console:
   - [Dashboard](05-ui/01-dashboard.md)
   - [Engagements](05-ui/02-engagements.md)
   - [Global Logger](05-ui/03-global-logger.md)
   - [Signatures](05-ui/04-signatures.md)
   - [Configuration editor](05-ui/05-configuration.md)
   - [Docs](05-ui/06-docs.md)
5. [Concepts](06-concepts.md) - the moving parts and how they fit.
6. [Troubleshooting](07-troubleshooting.md) - symptom to fix.

> [!note]
> kCaddy has no MCP server, so there is no MCP page in this guide.

## Quick start

```sh
curl -fsSL https://github.com/3a9f6a8896/kCaddy2/raw/main/install.sh | sh
kcaddy version
```

Then open `http://127.0.0.1:7770/` (the Console). See [Installation](01-installation.md).
