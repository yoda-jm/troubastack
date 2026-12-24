import { useState, type FormEvent } from "react";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { ApiError, api, type EmailRequest } from "../api";
import { useAuth } from "../auth";
import { AboutLink } from "../components/AboutLink";
import { AuthWordmark } from "../components/AuthWordmark";
import { ConfirmEmailCode } from "../components/ConfirmEmailCode";
import { EmailCode } from "../components/EmailCode";
import { ErrorBanner } from "../components/ErrorBanner";
import { OpenInApp } from "../components/OpenInApp";
import { type EmailSent, RESEND_SECONDS, forgetSent, pendingRegistration, saveSent } from "../emailSent";
import { NoLogin } from "../components/NoLogin";
import { safeNext } from "../safeNext";
import { useAuthMethods } from "../useAuthMethods";

export function Register() {
  const { register, refresh } = useAuth();
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const nextRaw = params.get("next");
  const next = safeNext(nextRaw);
  const [username, setUsername] = useState("");
  const [displayName, setDisplayName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [confirming, setConfirming] = useState<EmailRequest | null>(null); // T213
  // T215: where the server offers email login, the password is optional. Without one, a code creates the account.
  // T216: and on a server that takes none, there is no such field.
  const methods = useAuthMethods();
  const emailOffered = methods?.email === true;
  const [sent, setSent] = useState<EmailSent | null>(pendingRegistration);
  const [typing, setTyping] = useState(false);

  async function askCode(who: { username: string; displayName: string }, to: string) {
    const r = await api.registerByEmail({ ...who, email: to, next });
    const now = { id: r.requestId, at: Date.now(), email: to, register: who };
    saveSent(now);
    setSent(now);
    setTyping(false);
  }

  /** Without a password. The server sends nothing more to an address within a minute, and says nothing about it. */
  async function registerByEmail() {
    const who = { username: username.trim(), displayName: displayName.trim() };
    const to = email.trim();
    const wait = sent && sent.email === to ? Math.ceil(RESEND_SECONDS - (Date.now() - sent.at) / 1000) : 0;
    if (sent && wait > 0) {
      if (sent.register?.username === who.username && sent.register.displayName === who.displayName) {
        saveSent(sent);
        setTyping(false);
      } else setError(`An email was just sent to this address. Try again in ${wait} s.`);
      return;
    }
    await askCode(who, to);
  }

  function change() {
    if (sent?.register) {
      setUsername(sent.register.username);
      setDisplayName(sent.register.displayName);
      setEmail(sent.email);
    }
    forgetSent();
    setTyping(true);
  }

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setError(null);
    setBusy(true);
    try {
      if (emailOffered && !password) {
        await registerByEmail();
        return;
      }
      const u = await register({
        username,
        displayName: displayName || username,
        password,
        email: email || undefined,
      });
      // T213: the account exists from here on, so a code that cannot be sent never holds the person back.
      const sent = u.email && u.emailVerified === false ? await api.requestEmailConfirm().catch(() => null) : null;
      if (sent) setConfirming(sent);
      else navigate(next, { replace: true });
    } catch (err) {
      setError(
        err instanceof ApiError && err.status === 429
          ? `Too many people are registering right now. Try again in an hour${methods?.password ? ", or choose a password" : ""}.`
          : err instanceof ApiError
            ? err.message
            : "Registration failed",
      );
    } finally {
      setBusy(false);
    }
  }

  if (sent && !typing) {
    const who = sent.register!;
    return (
      <div className="auth-page">
        <AuthWordmark />
        <h1>Register</h1>
        <div className="card email-code">
          <p data-testid="register-sent">
            We sent an email to <strong>{sent.email}</strong>. Type its code here to create the account{" "}
            <strong>@{who.username}</strong>. Check the spam folder too.
          </p>
          <EmailCode
            sentAt={sent.at}
            submitLabel="Create account"
            onCode={async (code) => {
              try {
                const r = await api.verifyEmailLogin(sent.id, code);
                await refresh();
                navigate(safeNext(r.next), { replace: true });
              } catch (err) {
                if (!(err instanceof ApiError && err.status === 409)) throw err;
                // The username was free when the email left, and is not any more.
                change();
                setError(err.message);
              }
            }}
            onResend={() => askCode(who, sent.email)}
          />
          <p>
            <button type="button" className="link-button" data-testid="register-change" onClick={change}>
              Change my details
            </button>
          </p>
        </div>
      </div>
    );
  }

  if (confirming) {
    const done = () => navigate(next, { replace: true });
    return (
      <div className="auth-page">
        <AuthWordmark />
        <h1>Confirm your email</h1>
        <div className="card email-code">
          <p>Your account is ready. Confirm your address to be able to log in by email.</p>
          <ConfirmEmailCode email={email} first={confirming} onConfirmed={done} />
        </div>
        <button type="button" data-testid="confirm-skip" onClick={done}>
          Skip for now
        </button>
      </div>
    );
  }

  return (
    <div className="auth-page">
      <AuthWordmark />
      <h1>Register</h1>
      {!methods ? null : !methods.password && !methods.email ? (
        <NoLogin />
      ) : (
        <form onSubmit={onSubmit} className="card">
          <ErrorBanner message={error} />
          <label>
            Username
            <input
              data-testid="username"
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              autoComplete="username"
              required
            />
          </label>
          <label>
            Display name
            <input
              data-testid="displayName"
              value={displayName}
              onChange={(e) => setDisplayName(e.target.value)}
            />
          </label>
          <label>
            {emailOffered && !password ? "Email" : "Email (optional)"}
            <input
              data-testid="email"
              type="email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              autoComplete="email"
              required={emailOffered && !password}
            />
          </label>
          {methods.password && (
            <label>
              {emailOffered ? "Password (optional)" : "Password"}
              <input
                data-testid="password"
                type="password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                autoComplete="new-password"
                required={!emailOffered}
              />
            </label>
          )}
          {emailOffered && (
            <p className="muted">
              {methods.password ? "Without a password, you log in" : "You log in"} with a code sent to your address.
            </p>
          )}
          <button type="submit" data-testid="submit" disabled={busy}>
            {busy ? "Creating…" : "Create account"}
          </button>
        </form>
      )}
      <OpenInApp path={next} />
      <p>
        Already have an account?{" "}
        <Link to={nextRaw ? `/login?next=${encodeURIComponent(nextRaw)}` : "/login"}>Log in</Link>
      </p>
      <AboutLink />
    </div>
  );
}
