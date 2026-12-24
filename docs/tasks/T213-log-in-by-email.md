# T213 — Log in by email, without a password

Decided by VLL, 2026-12-22, on a longer spec in French kept in the project. This file is the working summary.
Lanes: **web-core** (stages 1 and 2), **mobile** (stage 3). One PR per stage.

## Why (VLL)

> "pouvoir se connecter sans password en envoyant un email qui log la personne sur un device, l'accès au mail
> fait auth. Fait que ce soit configurable et pas que ça casse un design ou un instant"

"instant" was read as "instance": a server that is already deployed.

## The five choices

1. The email carries a **QR code, a link and an 8-digit code**. The QR is the link. The code is the fallback:
   Windows app (no scanner), no camera, blocked images.
2. Only **confirmed** addresses give access. Each person confirms theirs once, while logged in. The server never
   checked an address before this task.
3. An unknown address **does not create an account**, and the answer does not say it is unknown.
4. The **password stays**. App versions already installed know nothing else.
5. The TroubaStage app is in scope, last.

Also decided:

- **Option off = not shown** in Studio, neither greyed nor explained. The profile's confirm button and the app follow
  the same rule.
- The confirmation email carries **a code only**. A link would let the stranger behind a mistyped address confirm it,
  then enter the account.
- A new account that gives an address gets its confirmation code straight away, and may skip it.

## Stage 1 — server (core)

- `[auth] email_login` (off) and `[smtp]`, with the key names ADR 0004 had reserved. Filling `[smtp]` alone turns
  nothing on. An unusable `[smtp]` warns at boot and the option stays off; the server still starts.
- `troubacore test-email <address>`.
- Routes, all 404 while the option is off except the first:

| Route | Session | Role |
|---|---|---|
| `GET /api/auth/methods` | no | `{password, email}`; a 404 means an older server: password only |
| `POST /api/auth/email/request` `{email, next?}` | no | 202 `{requestId, expiresInSeconds}`, whatever the address |
| `POST /api/auth/email/verify` `{requestId, code}` | no | opens the session; `{user, next}` |
| `GET /api/auth/email/link/{token}` | no | `{username, displayName}`; does not consume the link |
| `POST /api/auth/email/link/{token}` | no | opens the session; `{user, next}` |
| `POST /api/me/email/confirm-request` | yes | 202 `{requestId, expiresInSeconds}`; 429 at the send limit |
| `POST /api/me/email/confirm` `{requestId, code}` | yes | `{user, emailVerified}` |

- `GET` and `PATCH /api/me`, and every login, answer `emailVerified` only while the option is on.
- `verify` and `link` take `Content-Type: application/json` only (415 otherwise), so another site's form cannot log a
  visitor in to an account of its choosing.
- The link is `<public_url>/login-email/<token>`. The address never comes from the request's Host header. With no
  `public_url` the email carries the code only.
- 15 minutes, single use, 5 wrong codes, code bound to its request. Per account and address: 1 email a minute, 5 an
  hour, 10 a day. 60 an hour for the server (since T215, for each kind of email its own
  limit, and no daily limit for a login). Requests live in memory, as hashes.
- Changing the address ends the old one's access and warns it. A password reset drops the confirmation.

## Stage 2 — Studio

- Login page: "Email me a login link" under the form, then the code field. `next` is kept.
- `/login-email/:token`: "Log in as @name" and a button. The click consumes the link, the visit does not.
- Profile: a "Log in by email" card under the profile form, with "Confirm this address". Registration: the code step, skippable.
- The option off: every page is unchanged.

## Stage 3 — the app, and the invitation page

- "Sign in" offers email when `/api/auth/methods` says so. The existing scanner accepts `/login-email/` links, with
  the same server check as `/join/`. Windows: the code.
- "Open in TroubaStage" on `/login-email/`, on `/join/`, and on the login and register pages reached from an
  invitation. Android only, never inside the app's own Studio, independent of the email option.
- **Checked first, on an Android 13 emulator:** Android 12+ opens links of an unapproved domain in the browser, so a
  plain tap on a `/join/` link no longer reaches the app. Hence the button: an `intent://` address that names the app
  and keeps the http(s) scheme. App versions already installed therefore open `/join/` from it too.
- Without the app, or with one too old for the link, the browser comes back to the same page with `?noapp=1`. The page
  says so and links to the download.
- The app moves to the link's server only once signed in there. Looking at a link, or giving up, signs nobody out.
- A login asked from an invitation goes on with that invitation.
- "Sign in" asks a server about email login only once the person has settled on it: saved, tapped, or typed and left.

## Done when

- With no configuration, existing tests pass unchanged except the list of default settings, and an older `app.json`
  loads with its sessions still valid.
- Link, code, expiry, reuse, wrong codes, send limits and an unconfirmed address are covered with a fake SMTP server.
- Stage 2: `make e2e`. Stage 3: a real tablet, with and without the app, with a server on another domain; Windows CI.

## Not in T213

Self-service forgotten password; setting a password on an account that has none; emailing invitations; a list of
logged-in devices; scanning or opening links in the Windows app.
