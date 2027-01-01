# ADR 0008 · Pair one browser on a trusted private network

**Accepted** · [Architecture](../architecture.md#phone-pairing) · [Wi-Fi guide](../wifi.md)

## Context and options

An operator at home needs to open the controller from a phone camera and
continue existing Codex sessions. The phone's loopback address reaches the
phone itself. Binding every interface would widen the controller's reach.
Sharing the controller login code in a QR would give a copied link repeated
access. A hosted relay or VPN would introduce extra setup for this first step.

## Decision

Keep [management](0006-web-management.md) local by default. An explicit
`--manage --lan` adds a second listener for one assigned private IPv4 address.
Check the connected peer's subnet and bind each listener to its own expected
Host and browser origin. Share one workspace and one terminal writer registry.

Only the unlocked local browser can issue or revoke invitations. Render the
QR locally. Put a random, single-use value in the [URL fragment](https://developer.mozilla.org/en-US/docs/Web/URI/Reference/Fragment)
so the initial page request omits it. The client clears that fragment and
posts the value once to the LAN listener. A mutex serializes redemption with
replacement, expiry and revocation. The invitation lasts two minutes.

Issue a separate HttpOnly, SameSite=Strict cookie scoped to `/api/` for one
phone browser. Limit both the cookie and the server-side session to 12 hours.
Keep credentials in memory on the controller. Revocation cancels authenticated
phone requests and their WebSocket connections. A server restart requires a
new pairing. The original tmux run remains under the execution host's control.

## Consequences

This grants full workspace authority to the first browser that redeems the
link. Anyone with that cookie has the same authority until expiry or revocation.
The protocol does not establish hardware identity. The network filter limits
who can connect, while authentication still depends on possession of the secret.

The HTTP shortcut works without a phone certificate installation. Its traffic,
including the pairing exchange, terminal and cookie, can be intercepted or
modified. Restrict this mode to a trusted home network. For protected transport
use a trusted certificate and key on the LAN listener. This enables HTTPS,
WSS and the Secure cookie attribute. See the
[OWASP session guidance](https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html)
for the role of TLS and cookie attributes.

## When to revisit

Revisit transport and device identity before supporting public networks,
cellular access, durable device enrollment or multiple operators. Changes to
the address, controller process or browser storage can require another scan.
