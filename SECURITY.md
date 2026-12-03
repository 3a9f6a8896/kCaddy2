# Security policy

## Reporting a vulnerability

Please do not open a public issue for security problems. Report them privately to the
maintainers through the contact channel listed on the project page
(`https://github.com/3a9f6a8896/kcaddy2`), including the affected
version, reproduction steps, and impact. We aim to acknowledge reports within a few days.

## Supported versions

Only the latest release receives security fixes.

## Scope notes

kCaddy's Console binds to loopback by default; do not expose it to untrusted networks
without an authenticating reverse proxy.
