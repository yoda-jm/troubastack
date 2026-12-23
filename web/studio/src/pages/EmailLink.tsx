import { useEffect, useState } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { ApiError, api } from "../api";
import { useAuth } from "../auth";
import { AuthWordmark } from "../components/AuthWordmark";
import { ErrorBanner } from "../components/ErrorBanner";
import { OpenInApp } from "../components/OpenInApp";
import { safeNext } from "../safeNext";

const GONE = "This link has expired or was already used.";

/**
 * EmailLink is where the link of a login email lands (T213). Visiting only names the account: mail scanners visit
 * links, so it is the click that logs in and uses the link up. The path to land on comes from whoever asked for the
 * email, so it goes through safeNext and the router, never through location.
 */
export function EmailLink() {
  const { token = "" } = useParams<{ token: string }>();
  const { user, refresh } = useAuth();
  const navigate = useNavigate();
  const [target, setTarget] = useState<{ username: string } | null>(null);
  const [gone, setGone] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    let live = true;
    api.previewEmailLink(token).then(
      (t) => live && setTarget(t),
      (err) => {
        if (!live) return;
        if (err instanceof ApiError && err.status === 404) setGone(true);
        else setError("The server did not answer. Reload the page to try again.");
      },
    );
    return () => {
      live = false;
    };
  }, [token]);

  async function onLogin() {
    setError(null);
    setBusy(true);
    try {
      const r = await api.useEmailLink(token);
      await refresh();
      navigate(safeNext(r.next), { replace: true });
    } catch (err) {
      if (err instanceof ApiError && err.status < 500) setGone(true);
      else setError("The server did not answer. Try again.");
      setBusy(false);
    }
  }

  return (
    <div className="auth-page">
      <AuthWordmark />
      <h1>Log in</h1>
      {gone ? (
        <>
          <p data-testid="email-link-gone">{GONE}</p>
          <p>
            <Link to="/login">Ask for a new one</Link>
          </p>
        </>
      ) : (
        <div className="card email-code">
          <ErrorBanner message={error} />
          {target && (
            <>
              {user && user.username !== target.username && (
                <p data-testid="email-link-switch">
                  You are logged in as <strong>@{user.username}</strong>. This replaces that account on this device.
                </p>
              )}
              <button type="button" className="primary" data-testid="email-link-login" disabled={busy} onClick={() => void onLogin()}>
                {busy ? "Logging in…" : `Log in as @${target.username}`}
              </button>
              <OpenInApp path={`/login-email/${token}`} />
            </>
          )}
          {!target && !error && <p className="muted">Checking your link…</p>}
        </div>
      )}
    </div>
  );
}
