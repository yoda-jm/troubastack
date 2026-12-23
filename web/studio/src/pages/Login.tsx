import { useEffect, useState, type FormEvent } from "react";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { ApiError, api } from "../api";
import { useAuth } from "../auth";
import { AboutLink } from "../components/AboutLink";
import { AuthWordmark } from "../components/AuthWordmark";
import { EmailLogin } from "../components/EmailLogin";
import { ErrorBanner } from "../components/ErrorBanner";
import { OpenInApp } from "../components/OpenInApp";
import { safeNext } from "../safeNext";

export function Login() {
  const { login } = useAuth();
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const next = safeNext(params.get("next"));
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  // T213: until the server says it offers email login, the page is what it always was.
  const [emailOffered, setEmailOffered] = useState(false);
  const [byEmail, setByEmail] = useState(false);

  useEffect(() => {
    let live = true;
    void api.emailLoginOffered().then((on) => live && setEmailOffered(on));
    return () => {
      live = false;
    };
  }, []);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setError(null);
    setBusy(true);
    try {
      await login(username, password);
      navigate(next, { replace: true });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Login failed");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="auth-page">
      <AuthWordmark />
      <h1>Log in</h1>
      {byEmail ? (
        <EmailLogin next={next} onPassword={() => setByEmail(false)} />
      ) : (
      <>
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
          Password
          <input
            data-testid="password"
            type="password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            autoComplete="current-password"
            required
          />
        </label>
        <button type="submit" data-testid="submit" disabled={busy}>
          {busy ? "Logging in…" : "Log in"}
        </button>
      </form>
      {emailOffered && (
        <button type="button" data-testid="email-login" onClick={() => setByEmail(true)}>
          Email me a login link
        </button>
      )}
      </>
      )}
      <OpenInApp path={next} />
      <p>
        No account?{" "}
        <Link to={params.get("next") ? `/register?next=${encodeURIComponent(params.get("next")!)}` : "/register"}>
          Register
        </Link>
      </p>
      <AboutLink />
    </div>
  );
}
