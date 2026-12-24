# T219 — Nobody is left out without knowing why

From the review of T216 (#133): to do before anyone turns on a server without passwords. Lane: **web-core**.

- **Profile.** On such a server, someone without a confirmed address (let in by the operator's link) is told that they
  will need a new link next time, and what to do to log in by themselves.
- **Login page.** It says to ask the person who runs the server for a login link if one never confirmed an address. It
  says so to everyone: only where it applies, it would tell whether an address has an account.
- **Email to an address in use but never confirmed**, after a registration: it said to log in to that account, which is
  not possible there. It now says to ask for a login link.
- **Operator.** At boot, a server with email login logs how many accounts have no confirmed address.
- **Settings.** A yes/no value the server does not recognise is ignored with a warning, for every setting. It used to
  mean "no": a typing mistake could turn off passwords, or the encryption of the emails.
