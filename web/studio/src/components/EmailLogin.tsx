import { useState, type FormEvent } from "react";
import { useNavigate } from "react-router-dom";
import { ApiError, api } from "../api";
import { useAuth } from "../auth";
import { safeNext } from "../safeNext";
import { type EmailSent, recentSent, saveSent } from "../emailSent";
import { EmailCode } from "./EmailCode";
import { ErrorBanner } from "./ErrorBanner";

/** T219: shown to everyone, as saying it only where it applies would tell whether an address has an account. */
const noAddress = (
  <p className="muted" data-testid="email-login-help">
    If you never confirmed one, ask the person who runs this server for a login link.
  </p>
);

/**
 * EmailLogin is the login page's second way in (T213): ask for the address, then for the code of the email. Its link
 * does the same on /login-email/. The server never says whether the address is known or confirmed, so this must not
 * claim that an email was sent. Without `onPassword` it is the only way in (T216).
 */
export function EmailLogin({ next, onPassword }: { next: string; onPassword?: () => void }) {
  const { refresh } = useAuth();
  const navigate = useNavigate();
  const [email, setEmail] = useState("");
  const [sent, setSent] = useState<EmailSent | null>(null);
  const [typing, setTyping] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function send(to: string) {
    const r = await api.requestEmailLogin(to, next);
    const now = { id: r.requestId, at: Date.now(), email: to };
    saveSent(now);
    setSent(now);
    setTyping(false);
  }

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setError(null);
    const to = email.trim();
    const recent = recentSent(to);
    if (recent) {
      setSent(recent);
      setTyping(false);
      return;
    }
    setBusy(true);
    try {
      await send(to);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Failed to send the email");
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <div className="card email-code">
        {typing || !sent ? (
          <form onSubmit={onSubmit} className="email-code">
            <ErrorBanner message={error} />
            <label>
              Email
              <input
                data-testid="email-login-address"
                type="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                autoComplete="email"
                autoFocus
                required
              />
            </label>
            <p className="muted">It works with an address you have confirmed in your profile.</p>
            {!onPassword && noAddress}
            <button type="submit" data-testid="email-login-send" disabled={busy}>
              {busy ? "Sending…" : "Email me a login link"}
            </button>
          </form>
        ) : (
          <>
            <p data-testid="email-login-sent">
              If <strong>{sent.email}</strong> is confirmed on an account, an email is on its way. Open its link, or type
              its code here. Check the spam folder too.
            </p>
            {!onPassword && noAddress}
            <EmailCode
              sentAt={sent.at}
              submitLabel="Log in"
              onCode={async (code) => {
                const r = await api.verifyEmailLogin(sent.id, code);
                await refresh();
                navigate(safeNext(r.next), { replace: true });
              }}
              onResend={() => send(sent.email)}
            />
            <p>
              <button type="button" className="link-button" data-testid="email-login-other" onClick={() => setTyping(true)}>
                Use another address
              </button>
            </p>
          </>
        )}
      </div>
      {onPassword && (
        <button type="button" data-testid="password-login" onClick={onPassword}>
          Log in with my password
        </button>
      )}
    </>
  );
}
