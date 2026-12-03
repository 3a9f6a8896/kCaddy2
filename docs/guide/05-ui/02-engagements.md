# Engagements

An engagement is one kCaddy process together with its own `kcaddy.yaml`. Engagements let you run several independent setups side by side (for example one per project or test) and manage each one on its own.

![Engagements](../assets/engagements.png)

## The list

The table shows every engagement: its **name**, its **process** (or "No process" if nothing is running) and the path of its `kcaddy.yaml`. Use the search box to filter and **Columns** to choose what to show. There is always a **Default** engagement.

## Create an engagement

1. Press **New engagement**.
2. Give it a name and confirm. It gets its own folder and its own `kcaddy.yaml`.

## Open an engagement

Click a row to see its details.

- **Rename** changes the name.
- **Select for Configuration** makes this the engagement the [Configuration](05-configuration.md) pages work on. The list header shows which one is currently selected, and the engagement carries an **Active** badge.

### When a process is attached

You see its PID, parent PID, CPU, memory, state, threads and uptime, plus these controls:

| Button | Effect |
|--------|--------|
| Start / Stop | Start or stop the process |
| Reload | Apply the current `kcaddy.yaml` without a full restart |
| Restart | Stop and start again (asks for confirmation) |
| Kill | For processes the Console started itself: force-stop |
| Detach | For processes it only attached to: let go of it without stopping it |

### When there is no process

- **Run new process** starts one. You may optionally set a **Caddy binary folder** if Caddy is not in the default place.
- **Attach existing** connects to a process that is already running. You may optionally give its **Daemon socket path**.

## Peculiarities

- Saving a configuration does not restart anything by itself. Use **Reload** afterwards (the Configuration pages also offer a Reload button).
- Each engagement is isolated: changing one never touches another.

## Who sees it

Anyone who can reach the Console. There are no roles or logins, so keep the Console on the loopback address unless you have secured access another way. See [Configuration](../02-configuration.md).

## Related

- [CLI reference](../03-cli.md) for the same actions on the command line
- [Concepts](../06-concepts.md)
- [Troubleshooting](../07-troubleshooting.md)
