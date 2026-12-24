# T214 — List the devices logged in to my account, and disconnect them

Asked by VLL, 2026-12-24: "Liste des appareils oui, avec déconnecter." Lane: **web-core**. One PR.

## What

- The profile has a "Your devices" card, on every server, whether it offers email login or not. Each line: the browser
  or app and what it runs on, the last use, the login date. This device comes first and is marked; it has no button
  (that is "Log out").
- "Disconnect" ends one session, after a question. "Disconnect all the others" appears with two others or more.
- An old account can hold hundreds of forgotten sessions: eight lines show, then "Show all".

## Server

| Route (session needed) | Role |
|---|---|
| `GET /api/me/devices` | `{devices: [{id, device, createdAt, lastSeenAt?, current}]}`, this device first, then last used first |
| `DELETE /api/me/devices/{id}` | ends one of the caller's sessions; 404 for any other id |
| `DELETE /api/me/devices` | ends all of them but the one asking |

- `id` is derived from the stored hash of the token. Neither the token nor its hash is sent.
- Only a short label is stored ("Firefox on Linux"). No User-Agent, no IP address.
- The last use is written once an hour at most.
- The app signs in with a client that does not say what it runs on: "TroubaStage", then "TroubaStage on <model>" once
  Studio has been opened in it. The app needs no change.
- A session opened before T214 stays valid. It shows as "Unknown device" until it is used again.
- An editor left open on a disconnected device can no longer write, and its live view closes within a minute. The same
  now holds after a logout or a password reset.

## Not in T214

Ending sessions by themselves after some time; an email about a new device; a list for band admins.
