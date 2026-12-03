# Dashboard

The Dashboard is the Console's landing page: a one-screen summary of how your kCaddy setup is doing right now.

![Dashboard](../assets/dashboard.png)

## What it shows

| Counter | Meaning |
|---------|---------|
| Sites | Number of sites in the configuration |
| Requests | Requests captured in the access logs |
| WAF hits | Requests the web application firewall (WAF) flagged |
| Logs | Log files currently collected |
| Usage | How many managed processes are running, shown as "n/m running" |
| RAM | Memory used by the managed processes |
| Logs on disk | Space the collected logs take |

A value that is not available (for example, no process is running) is shown as an em dash (—). That is normal on a fresh install.

## How to use it

- Open the Console and look at the Dashboard first. A quick glance tells you whether processes are running and traffic is arriving.
- Press **Refresh** to reload the numbers.
- If the page shows an error, use the retry button. A persistent error usually means the management server is not reachable; see [Troubleshooting](../07-troubleshooting.md).

## What you can configure here

Nothing. The Dashboard is read-only. To change what is counted, go to [Configuration](05-configuration.md); to start or stop processes, use [Engagements](02-engagements.md).

## Who sees it

The Console has no login and no roles. Anyone who can reach the Console address (by default only your own machine, via the loopback address) sees the same Dashboard.

## Related

- [Installation](../01-installation.md)
- [Concepts](../06-concepts.md)
