# ADR 0002 · Share one web console across desktop and mobile

**Accepted** · [Architecture](../architecture.md)

## Context and options

Users need to check work from a phone and operate sessions from a desktop. A CLI alone
would make phone access awkward. Native clients offer platform-specific controls but
would require separate distribution and maintenance.

## Decision

Build a responsive web console with a Progressive Web App (PWA) entry point. Serve
the UI and API from the [controller](0001-go-controller.md) on the same origin in
the bundled build. Keep the CLI available for direct operations and automation.

## Consequences

One frontend serves both screen sizes. A home-screen icon still needs a reachable
controller. The initial loopback listener limits access to the controller machine.
Phone access requires a separate network path and authenticated, authorized access.
Test touch input, keyboard behavior and reconnection on real devices as the terminal
becomes available.

## When to revisit

Consider a native client if device tests show that browser limitations prevent
essential terminal input, background notifications or reliable return to a session.
