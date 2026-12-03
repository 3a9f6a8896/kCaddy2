# Configuration

The Configuration area is where you edit the `kcaddy.yaml` of an engagement: directly as text, through guided forms, or piece by piece. It has six tabs.

> [!note]
> For the file format itself, see [Configuration](../02-configuration.md). For what an engagement is, see [Engagements](02-engagements.md).

## Things every tab shares

- **Engagement picker** at the top chooses which engagement you are editing.
- **Drift banner**: appears when `kcaddy.yaml` was changed outside the Console and no longer matches the live scenario. Choose **Adopt kcaddy.yaml into scenario** to keep the file's content, or **Re-apply scenario** to overwrite the file with the scenario.
- **Reload banner**: after a change is saved, press **Reload** to make the running process use it.

Anyone who can reach the Console can use all of these tabs; there are no logins or roles.

## kcaddy.yaml

![kcaddy.yaml editor](../assets/configuration-yaml.png)

The raw file in an editor. It starts read-only; press **Edit** to change it.

- **Validate** checks the text and lists **Issues**.
- **Save** writes the file. An "Unsaved changes" marker shows pending edits, and a conflict notice appears if the file changed underneath you.
- **Cancel** asks before discarding edits.
- A short checksum badge identifies the current version.

## Guided

![Guided](../assets/configuration-guided.png)

Create a new scenario step by step. Pick a base, **From this engagement** or one of the **Starters**, type a **Scenario name** and press **Continue**. A new scenario is saved but not made live automatically. Switch between **New scenario** and **Wizard draft** with the toggle at the top to continue an unfinished one.

Starters with variables (for example `c2-generic`) open a short **Variables** step first: pick the scheme, enter a port (1-65535; out-of-range values show an error and block **Generate and open**), domains and upstream.

![Guided variables step](../assets/configuration-guided-variables.png)

## Scenarios

![Scenarios](../assets/configuration-scenarios.png)

A scenario is a saved, named version of the configuration. The one marked **Live** is what `kcaddy.yaml` contains.

- **New scenario** and **Import YAML** (a `.yaml` or `.yml` file, validated first) add scenarios.
- Select one to see its **Objects** (sections, names, issues, what uses what) or its **Source** (the YAML).
- **Set live** writes it to `kcaddy.yaml` (it does not reload; use the Reload banner). **Duplicate**, **Rename** and **Delete** are also here. The live scenario cannot be deleted; set another one live first.

## Templates

![Templates](../assets/configuration-templates.png)

Reusable building blocks, chosen per section. **Add to scenario** copies one in, **Open in Components** edits it, and **Duplicate** and **Delete** do what they say.

## Components

![Components](../assets/configuration-components.png)

Edit a scenario one object at a time (sites, reverse proxies, headers, matchers and so on) with forms instead of raw YAML. You can **Create**, **Duplicate** and **Delete** objects, **Move to templates**, or jump to **Open in YAML editor**. Components are locked while the drift banner is showing; resolve the drift first.

## File Explorer

![File Explorer](../assets/configuration-files.png)

Browse and edit the runtime files of the engagement (the files kCaddy reads and writes), with a tree, a filter box and an editor. **Reload from disk** refreshes the tree. If the Console is reached from another machine, changes are blocked unless the server was started with `KCADDY_MGMT_ALLOW_FS_MUTATIONS=1`.

## Related

- [Configuration reference](../02-configuration.md)
- [CLI reference](../03-cli.md)
- [Concepts](../06-concepts.md)
- [Troubleshooting](../07-troubleshooting.md)
