# KiteMux documentation

Read the [architecture overview](architecture.md) for the current components and their
boundaries. See [local development](../README.md#develop) for build and test commands.
Start with [host and session management](management.md) to operate the workspace in a browser.
Use the [Wi-Fi guide](wifi.md) to pair a phone with a controller on the same private network.
The [Codex guide](codex.md) covers remote setup, interactive prompts and continuity.
The [SSH session guide](sessions.md) covers prerequisites, commands, recovery and
continuity checks.
The [browser terminal guide](browser-terminal.md) covers access, touch controls,
reattachment and end-to-end testing.

## Architecture decision records

| Record | Status | Decision |
| --- | --- | --- |
| [0001](adr/0001-go-controller.md) | Accepted | Build the self-hosted controller in Go |
| [0002](adr/0002-web-first.md) | Accepted | Share one Web + PWA client across desktop and mobile |
| [0003](adr/0003-ssh-tmux-runtime.md) | Accepted | Keep the workload on the execution host under tmux |
| [0004](adr/0004-run-identity.md) | Accepted | Reserve a run identity before sending a start |
| [0005](adr/0005-browser-terminal.md) | Accepted | Attach one browser writer to an explicitly shared run |
| [0006](adr/0006-web-management.md) | Accepted | Enable browser host and session management explicitly |
| [0007](adr/0007-interactive-codex.md) | Accepted | Launch interactive Codex CLI directly in a dedicated tmux pane |
| [0008](adr/0008-phone-pairing.md) | Accepted | Pair one phone through a separate, opt-in LAN listener |

## Keeping the record useful

Maintain the current behavior in the overview and operational guides. For a consequential
choice, add a numbered Markdown record under `adr/` and link it here. Describe the problem,
options, decision, consequences and conditions for reconsideration. Mark open choices
**Proposed**. When a decision changes, link the old and new records and mark the old one
**Superseded** so the rationale remains available.
