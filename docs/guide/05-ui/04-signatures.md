# Signatures

Signatures describe clients the edge should recognise: an IP address, a user agent, or a TLS fingerprint (JA4). Each one carries a **verdict** (good or bad) and a **mode**, and groups of them feed the blacklist and whitelist.

![Signatures](../assets/signatures.png)

The page has three tabs: **Catalog**, **Lists** and **How it works**.

> [!note]
> Changing signatures needs the database-backed storage. Without it, the page can be viewed but add, import and edit actions are refused with a "database required" message. See [Configuration](../02-configuration.md).

## Honeypot status strip

At the top you see the honeypot **trigger** path, how many signatures are **participating**, the log **tailer** state, and when the catalog was last **materialized** (turned into the lists the edge uses). **Materialize now** rebuilds it immediately.

## Catalog

The catalog is the full set of signatures.

- Filter by **Kind** (ip, ua, ja4), **Verdict** (good, bad); each of Kind, Verdict and Mode has an **All** option, **Mode** ("Don't detect", "Detect only") and **Lists** (Blacklist, Whitelist), or search by text, last-seen site or JA4 parts.
- **Add signature** asks for the kind, mode, value and verdict.
- **Export** downloads everything as `signatures-export.json`.
- **Import** takes that JSON (pasted into the dialog) and adds the entries in batches.
- Open a row to change its **Verdict** or **Mode**, see its recent **Events**, or **Delete** it (a soft delete).

## Lists

The Lists tab shows the resulting blacklist and whitelist sources. **Apply modules** pushes the current result to the edge. Open a source to see what it contains.

## How it works

A short built-in explanation of how verdicts and modes combine. Read it before switching a signature from detect-only to enforcing.

## Who sees it

Anyone who can reach the Console; there are no logins or roles.

## Related

- [Global Logger](03-global-logger.md) to find clients worth adding
- [Concepts](../06-concepts.md)
- [Troubleshooting](../07-troubleshooting.md)
