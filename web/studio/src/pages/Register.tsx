import { useState, type FormEvent } from "react";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { ApiError, api, type EmailRequest } from "../api";
import { useAuth } from "../auth";
import { AboutLink } from "../components/AboutLink";
import { AuthWordmark } from "../components/AuthWordmark";
import { ConfirmEmailCode } from "../components/ConfirmEmailCode";
import { ErrorBanner } from "../components/ErrorBanner";
import { OpenInApp } from "../components/OpenInApp";
import { safeNext } from "../safeNext";

export function Register() {
  const { register } = useAuth();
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

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setError(null);
    setBusy(true);
    try {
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
      setError(err instanceof ApiError ? err.message : "Registration failed");
    } finally {
      setBusy(false);
    }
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
          Email (optional)
          <input
            data-testid="email"
            type="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            autoComplete="email"
          />
        </label>
        <label>
          Password
          <input
            data-testid="password"
            type="password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            autoComplete="new-password"
            required
          />
        </label>
        <button type="submit" data-testid="submit" disabled={busy}>
          {busy ? "Creating…" : "Create account"}
        </button>
      </form>
      <OpenInApp path={next} />
      <p>
        Already have an account?{" "}
        <Link to={nextRaw ? `/login?next=${encodeURIComponent(nextRaw)}` : "/login"}>Log in</Link>
      </p>
      <AboutLink />
    </div>
  );
}
