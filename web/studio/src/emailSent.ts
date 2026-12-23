/** The server sends one email a minute to an address (T213). Asking sooner sends nothing. */
export const RESEND_SECONDS = 60;

export type EmailSent = { id: string; at: number; email: string };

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
  try {
    const last = JSON.parse(sessionStorage.getItem(SENT_KEY) ?? "null") as EmailSent | null;
    return last && last.email === email && Date.now() - last.at < RESEND_SECONDS * 1000 ? last : null;
  } catch {
    return null;
  }
}
