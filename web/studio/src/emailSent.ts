/** The server sends one email a minute to an address (T213). Asking sooner sends nothing. */
export const RESEND_SECONDS = 60;

/** `register` holds the names typed when the code is one that creates an account (T215). */
export type EmailSent = { id: string; at: number; email: string; register?: { username: string; displayName: string } };

/** The last request of this tab. Asking again within the minute sends nothing, and the code of the first email only
 *  works with its request, so it must survive a detour by the password form, and a phone dropping the page while the
 *  person reads the email. */
const SENT_KEY = "trouba_email_login";
export function saveSent(sent: EmailSent) {
  try {
    sessionStorage.setItem(SENT_KEY, JSON.stringify(sent));
  } catch {
    // Storage refused: only those two cases are lost.
  }
}
/** Called once logged in, whichever way: nothing of it stays in the tab. */
export function forgetSent() {
  try {
    sessionStorage.removeItem(SENT_KEY);
  } catch {
    // Nothing was stored either.
  }
}
export function recentSent(email: string): EmailSent | null {
  const last = lastSent();
  return last && last.email === email && Date.now() - last.at < RESEND_SECONDS * 1000 ? last : null;
}
/** The registration whose code can still be typed: the page may have been dropped while the person read the email. */
export function pendingRegistration(): EmailSent | null {
  const last = lastSent();
  return last?.register && Date.now() - last.at < 15 * 60_000 ? last : null;
}
function lastSent(): EmailSent | null {
  try {
    return JSON.parse(sessionStorage.getItem(SENT_KEY) ?? "null") as EmailSent | null;
  } catch {
    return null;
  }
}
