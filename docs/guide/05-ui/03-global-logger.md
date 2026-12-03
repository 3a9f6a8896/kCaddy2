# Global Logger

The Global Logger is the Console's view of your **access logs**: every request captured at the edge, with firewall (WAF) and TLS fingerprint (JA4) detail. It turns a pile of log files into something you can search and filter.

![Global Logger](../assets/global-logger.png)

## Why use it

To answer questions such as "who hit `/admin`?", "which requests were blocked?" or "what is this client doing?" without opening log files by hand.

## Reading the page

- The strip at the top shows how many **Audit**, **WAF** and **Total** log files were found. If the log folder does not exist yet, you see a "missing" note and an empty table.
- **Refresh** controls how often the table updates (Off, 5s, 10s, 30s or 60s; step with the arrows). New requests that arrive while you are reading are buffered so the table does not jump under you.
- The table lists method, path, query, remote IP, user agent, site and group, and more. **Columns** chooses what is shown.

## Finding things

- **Search** matches text across the rows.
- **Quick filters** narrow by **Method**, **Group**, **Site** and **Tags**. The **Site** chips appear when there are at least two sites (a dropdown beyond 15). The number on each chip is how many rows match. Select several chips to combine them.
- **Clear filters** resets everything.
- Long lists load page by page as you scroll or page forward.

## Row details

Open a row (the **...** menu or click it) to see the full request: all fields, body, headers, and ready-made `curl` commands to replay the request.

## Deleting rows

1. Tick the boxes of the rows you want to remove.
2. Press **Delete selected (n)** and confirm.

Deletion hides the rows (it is a soft delete); it is not a permanent erase. Rows that come from the read-only firewall log source cannot be removed this way and report 0 deleted.

## Who sees it

Anyone who can reach the Console. There are no logins or roles. Logs can contain IP addresses and request details, so protect access to the Console accordingly.

## Related

- [Signatures](04-signatures.md) for acting on the clients you find here
- [Concepts](../06-concepts.md)
- [Troubleshooting](../07-troubleshooting.md) if the page stays empty
