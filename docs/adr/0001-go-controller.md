# ADR 0001 · Use Go for the self-hosted controller

**Accepted** · [Architecture](../architecture.md)

## Context and options

One person should be able to run KiteMux on a personal machine and manage several
connections. TypeScript would share a language with the browser, Rust offers fine control
over resources, and .NET would draw on existing experience.

## Decision

Use Go for the CLI and HTTP server. Share session operations between entry points as
they become available. Embed the built [web console](0002-web-first.md) in the release
binary with `go:embed`. Go's concurrency model and single-binary distribution fit the
initial development and installation goals.

## Consequences

Running the bundled console requires no Node.js installation. Building it still needs
both toolchains, and changing the embedded UI requires rebuilding the binary. The
[SSH runtime](0003-ssh-tmux-runtime.md) also requires external tools.

## When to revisit

Reconsider packaging if the UI needs an independent release cycle. Reassess the runtime
if measurements on target hosts show that Go cannot meet connection or memory needs.
