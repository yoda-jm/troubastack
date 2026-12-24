# T216 — A server without passwords, and the operator's login link

Asked by VLL, 2026-12-24: "On peut être en mode pur email dans TroubaStack, ça pourrait être sympa à terme?" He
validated the "email only" spec the same day, with its three choices. Lane: **web-core**. One PR, after T215. The
TroubaStage app follows in its own task.

## What it does

- `auth.password_login` / `TROUBA_PASSWORD_LOGIN`, default `true`. With `false` the server refuses every password:
  registering, logging in, changing one, making or using a reset link. Refused by the server, not only hidden.
- Studio shows no password field, no "change password" and no "reset password" for members of a band. With neither
  passwords nor emails, the login page says that nobody can log in now and whom to ask.
- Password hashes stay stored. Turning the option back on restores them.
- A broken email setup does not bring passwords back. The server starts, and warns.

## The operator's login link

`troubacore login-link <username>` prints `<site>/login-email/<token>`: 24 hours, single use, survives a restart. It
works on any server, with email login on or off, and while the server runs (admin socket) or is stopped. It is for an
account without a confirmed address (choice 1). It confirms no address: the person adds theirs once logged in.

It is a command only. Over HTTP it would let whoever may call it open any account, and a band admin is not the
server's operator (VLL: "Non pour l'admin").

## Server

| Route | Change |
|---|---|
| `GET /api/auth/methods` | `password`: false when passwords are off |
| password routes | 403 when passwords are off |
| `GET` / `POST` email-link routes of T213 | also accept the operator's link |

## Not in T216

The app; turning the mode on anywhere (each operator's decision); a session that ends after a long disuse.
