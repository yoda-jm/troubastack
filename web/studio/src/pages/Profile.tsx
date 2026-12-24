/**
 * Profile / account page (/me). Sections: edit profile (displayName, email,
 * avatar kind), change password, and a personal invite QR encoding `@username`
 * that a band admin can scan to invite this user. The QR is rendered client-side
 * (offline-safe) via the qrcode library to an inline SVG string.
 */
import { useEffect, useRef, useState, type FormEvent } from "react";
import QRCode from "qrcode";
import { ApiError, api, type AvatarKind, type EmailRequest } from "../api";
import { useAuth } from "../auth";
import { ConfirmEmailCode } from "../components/ConfirmEmailCode";
import { Devices } from "../components/Devices";
import { ErrorBanner } from "../components/ErrorBanner";
import { Avatar } from "../components/Avatar";

const AVATAR_KINDS: Exclude<AvatarKind, "">[] = ["man", "woman", "neutral"];

export function Profile() {
  const { user, refresh } = useAuth();

  if (!user) return <div className="page">Loading…</div>;

  return (
    <div className="page">
      <h1>Your profile</h1>
      <EditProfile
        initialDisplayName={user.displayName}
        initialEmail={user.email ?? ""}
        initialAvatar={user.avatarKind || "neutral"}
        emailIsOnlyKey={user.hasPassword === false && user.emailVerified === true}
        onSaved={refresh}
      />
      {user.emailVerified !== undefined && (user.email || user.hasPassword === false) && (
        <EmailAccess key={user.email} email={user.email ?? ""} confirmed={user.emailVerified} hasPassword={user.hasPassword !== false} onConfirmed={refresh} />
      )}
      <Devices />
      {user.hasPassword !== false && <ChangePassword />}
      <PersonalQR username={user.username} />
    </div>
  );
}

function EditProfile({
  initialDisplayName,
  initialEmail,
  initialAvatar,
  emailIsOnlyKey,
  onSaved,
}: {
  initialDisplayName: string;
  initialEmail: string;
  initialAvatar: AvatarKind;
  /** T215: no password, so a new address replaces the present one only once its code is typed. */
  emailIsOnlyKey: boolean;
  onSaved: () => Promise<void>;
}) {
  const [displayName, setDisplayName] = useState(initialDisplayName);
  const [email, setEmail] = useState(initialEmail);
  const [avatarKind, setAvatarKind] = useState<AvatarKind>(initialAvatar || "neutral");
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [changing, setChanging] = useState<{ email: string; request: EmailRequest } | null>(null);

  async function onSave(e: FormEvent) {
    e.preventDefault();
    setError(null);
    setNotice(null);
    setChanging(null);
    setBusy(true);
    try {
      const to = email.trim();
      const swap = emailIsOnlyKey && to !== "" && to.toLowerCase() !== initialEmail.toLowerCase();
      await api.updateProfile({ displayName, avatarKind, ...(swap ? {} : { email }) });
      if (swap) setChanging({ email: to, request: await api.requestEmailConfirm(to) });
      await onSaved();
      setNotice(swap ? null : "Profile saved.");
    } catch (err) {
      setError(
        err instanceof ApiError && err.status === 429
          ? "Too many emails were sent. Wait a minute, then try again."
          : err instanceof ApiError
            ? err.message
            : "Failed to save profile",
      );
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="card">
      <h2>Edit profile</h2>
      <form onSubmit={onSave}>
        <label>
          Display name
          <input
            data-testid="profile-displayname"
            value={displayName}
            onChange={(e) => setDisplayName(e.target.value)}
            required
          />
        </label>
        <label>
          Email
          <input
            data-testid="profile-email"
            type="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            autoComplete="email"
          />
        </label>

        <fieldset className="avatar-picker">
          <legend>Avatar</legend>
          <div className="inline-form">
            {AVATAR_KINDS.map((k) => (
              <label key={k} className={`avatar-option${avatarKind === k ? " selected" : ""}`}>
                <Avatar user={{ displayName, avatarKind: k }} size={40} />
                <span>{k}</span>
                <input
                  type="radio"
                  name="avatarKind"
                  value={k}
                  data-testid={`profile-avatar-${k}`}
                  checked={avatarKind === k}
                  onChange={() => setAvatarKind(k)}
                />
              </label>
            ))}
          </div>
        </fieldset>

        <button type="submit" data-testid="profile-save" disabled={busy}>
          {busy ? "Saving…" : "Save profile"}
        </button>
        {notice && (
          <span className="notice" data-testid="profile-notice">
            {notice}
          </span>
        )}
      </form>
      <ErrorBanner message={error} />
      {changing && (
        <div className="email-code" data-testid="email-change">
          <p>
            You keep logging in with <strong>{initialEmail}</strong> until you type the code sent to the new address.
          </p>
          <ConfirmEmailCode
            key={changing.request.requestId}
            email={changing.email}
            first={changing.request}
            change
            onConfirmed={() => {
              setChanging(null);
              setNotice("Email address changed.");
              void onSaved();
            }}
          />
        </div>
      )}
    </section>
  );
}

/** EmailAccess (T213) says whether the saved address can log in, and confirms it. Not rendered when the server does
 *  not offer email login. Someone let in by the operator's link, on a server without passwords, is told that they need
 *  a confirmed address to get in again (T219). A card of its own, right under the address: its code form cannot nest in the profile form. */
function EmailAccess({
  email,
  confirmed,
  hasPassword,
  onConfirmed,
}: {
  email: string;
  confirmed: boolean;
  hasPassword: boolean;
  onConfirmed: () => Promise<void>;
}) {
  return (
    <section className="card email-code" data-testid="email-access">
      <h2>Log in by email</h2>
      {confirmed ? (
        <p data-testid="email-confirmed">
          <strong>{email}</strong> is confirmed. Anyone who can read this mailbox can log in to your account
          {hasPassword ? ", even after you change your password" : ""}.
        </p>
      ) : (
        <>
          <p data-testid="email-unconfirmed">
            {email ? (
              <>
                <strong>{email}</strong> is not confirmed yet.
              </>
            ) : (
              "Your account has no email address."
            )}{" "}
            {hasPassword
              ? "Confirm it to be able to log in without your password."
              : `Next time, you will need a new login link from the person who runs this server. To log in by yourself, ${email ? "confirm it" : "add your address above, then confirm it"}.`}
          </p>
          {email && <ConfirmEmailCode email={email} onConfirmed={() => void onConfirmed()} />}
        </>
      )}
    </section>
  );
}

function ChangePassword() {
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [confirm, setConfirm] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function onSave(e: FormEvent) {
    e.preventDefault();
    setError(null);
    setNotice(null);
    if (next !== confirm) {
      setError("New password and confirmation do not match.");
      return;
    }
    setBusy(true);
    try {
      await api.changePassword(current, next);
      setCurrent("");
      setNext("");
      setConfirm("");
      setNotice("Password changed.");
    } catch (err) {
      if (err instanceof ApiError && err.status === 403) {
        setError("Current password is incorrect.");
      } else {
        setError(err instanceof ApiError ? err.message : "Failed to change password");
      }
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="card">
      <h2>Change password</h2>
      <form onSubmit={onSave}>
        <label>
          Current password
          <input
            data-testid="pw-current"
            type="password"
            value={current}
            onChange={(e) => setCurrent(e.target.value)}
            autoComplete="current-password"
            required
          />
        </label>
        <label>
          New password
          <input
            data-testid="pw-new"
            type="password"
            value={next}
            onChange={(e) => setNext(e.target.value)}
            autoComplete="new-password"
            required
          />
        </label>
        <label>
          Confirm new password
          <input
            data-testid="pw-confirm"
            type="password"
            value={confirm}
            onChange={(e) => setConfirm(e.target.value)}
            autoComplete="new-password"
            required
          />
        </label>
        <button type="submit" data-testid="pw-save" disabled={busy}>
          {busy ? "Changing…" : "Change password"}
        </button>
        {notice && (
          <span className="notice" data-testid="pw-notice">
            {notice}
          </span>
        )}
      </form>
      <ErrorBanner message={error} />
    </section>
  );
}

function PersonalQR({ username }: { username: string }) {
  const ref = useRef<HTMLDivElement>(null);
  const handle = `@${username}`;

  useEffect(() => {
    let cancelled = false;
    QRCode.toString(handle, { type: "svg", margin: 1, width: 192 })
      .then((svg) => {
        if (!cancelled && ref.current) ref.current.innerHTML = svg;
      })
      .catch(() => {
        if (!cancelled && ref.current) ref.current.textContent = handle;
      });
    return () => {
      cancelled = true;
    };
  }, [handle]);

  return (
    <section className="card">
      <h2>Your invite QR</h2>
      <p className="muted">Show this to a band admin to invite you</p>
      <div className="qr" data-testid="profile-qr" ref={ref} />
      <p>
        <strong>{handle}</strong>
      </p>
    </section>
  );
}
