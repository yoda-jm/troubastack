# T218 — An open editor follows the band membership

Found by the reviewer of T214 (#130), older than it. VLL's OK to fix it: 2026-12-24. Lane: **web-core**, server only.

**Bug.** The realtime socket of a song checked the membership and the role only when it opened. Someone who left the
band, or was removed from it, went on editing a song they had open, for as long as the page stayed open. A conductor
turned back into a member kept the conductor's rights there.

**Rule.** The socket checks the session, the membership, the song and the role again:

- before every edit. Session ended, no longer in the band, or song deleted: the edit is not saved and the socket
  closes. Role changed: the edit is judged with the present role;
- at every ping (54 s), so a page that only reads stops receiving the others' edits too.
