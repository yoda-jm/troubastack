# T215 — Register by email, without a password

Asked by VLL, 2026-12-24: "fais l'inscription par email." The design is part of the "email only" spec he validated the
same day (three choices, all as recommended). Lane: **web-core**. One PR. The next step is T216, the server that accepts
no password at all.

It replaces choice 3 of T213 ("an unknown address does not create an account") for the registration page only: the
login page still creates nothing and still does not say that an address is unknown.

## What a person sees

- Where the server offers email login, the password of the registration form is optional. With one, nothing changes.
- Without one: username, display name, address, then the 8-digit code of the email. The right code creates the account,
  its address already confirmed, logs in, and goes back to the invitation the person came from.
- The email carries no link. After a typing mistake in the address, a link would let a stranger create the account.
- An address that has an account is not revealed on screen. If it is confirmed there, the email says that the account
  exists and logs in to it, by its link or by the same code field. If it never was, the email says so and gives no way
  in: nobody has proved that the account and the mailbox belong to the same person.
- An account whose confirmed address is its only way in cannot lose it: the profile refuses to empty it, and a new
  address replaces it only once its own code is typed. "Change password" is hidden for an account that has none.

Anyone can register, as before (VLL, choice 3).

## Server

| Route | Session | Role |
|---|---|---|
| `POST /api/auth/email/register` `{username, displayName?, email, next?}` | no | 202 `{requestId, expiresInSeconds}`; 409 username taken; 429 hourly limit; 404 option off |
| `POST /api/auth/email/verify` `{requestId, code}` | no | as in T213, and creates the account first for a registration; 409 if its username went meanwhile |
| `POST /api/me/email/confirm-request` `{email?}` | yes | as in T213; with `email`, a new address that replaces the present one once confirmed |

- Nothing is stored before the code is typed, so the username stays free until then.
- `GET /api/me` and the logins answer `hasPassword`, only while the option is on.
- Each kind of email has its own hourly limit for the server: 60 logins, 30 confirmations, 20 registrations. So login
  emails depend on no other kind. The limits per address of T213 apply too, silently for a registration.
- Login emails no longer have a daily limit, only 5 an hour (VLL, 2026-12-24). The other emails keep 10 a day.
- The registration email shows nothing the visitor typed. Other emails to an unconfirmed address name the account only
  when its username is a plain word: a username is free text, and could otherwise carry an advert or a link.

## Not in T215

Setting a password on an account that has none; registration by invitation only; limits on usernames.
