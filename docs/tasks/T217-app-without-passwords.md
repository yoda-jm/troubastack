# T217 — The app on a server without passwords

Last step of the "email only" spec VLL validated on 2026-12-24. Lane: **app**, after T216. One PR. Landing it publishes a
new version of TroubaStage.

- The app already asks `GET /api/auth/methods`. It now reads `password` too. An older server does not send it, or
  answers 404: passwords, as before.
- **No passwords:** Connect and the sign-in step of an invitation start with the email, with no password field and no
  "Use my password". It says to ask for a login link if one never confirmed an address, as Studio does (T219).
- **An invited newcomer** creates the account in the app, by username, display name, address and code (T215), and goes
  on with the invitation. The app's password form would be refused there.
- **Neither passwords nor emails:** the app says so, and whom to ask. The operator's login link of T216 opens in the
  app like an emailed one, and is pasted in the Invite tab of Connect.
- **The first question got no answer:** the password form shows, is refused, and the app asks again.
- Another username for the same address within a minute is refused in the app: the server would silently send no second
  email, and the code of the first would not match.

## Not in T217

Registering by email in the app where the server also takes passwords: the password form stays there.
