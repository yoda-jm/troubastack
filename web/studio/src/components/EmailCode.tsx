import { useEffect, useState, type FormEvent } from "react";
import { ApiError } from "../api";
import { ErrorBanner } from "./ErrorBanner";

/** The server sends one email a minute (T213). Asking sooner sends nothing, so the button waits. */
export const RESEND_SECONDS = 60;

/**
 * EmailCode is the field for an emailed code (T213), shared by login, registration and the profile. `sentAt` is when
 * the email was asked for; `onResend` asks for another one.
 */
export function EmailCode({
  sentAt,
  submitLabel,
  onCode,
  onResend,
}: {
  sentAt: number;
  submitLabel: string;
  onCode: (code: string) => Promise<void>;
  onResend: () => Promise<void>;
}) {
  const [code, setCode] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [now, setNow] = useState(Date.now);
  const wait = Math.min(RESEND_SECONDS, Math.ceil(RESEND_SECONDS - (now - sentAt) / 1000));

  useEffect(() => {
    setNow(Date.now());
    const t = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(t);
  }, [sentAt]);

  async function run(action: () => Promise<void>, refused: string) {
    setError(null);
    setBusy(true);
    try {
      await action();
    } catch (err) {
      setError(err instanceof ApiError && err.status < 500 ? refused : "The server did not answer. Try again.");
    } finally {
      setBusy(false);
    }
  }

  function onSubmit(e: FormEvent) {
    e.preventDefault();
    void run(() => onCode(code), "This code is wrong or no longer valid. If it keeps failing, ask for a new email.");
  }

  return (
    <form onSubmit={onSubmit} className="email-code">
      <ErrorBanner message={error} />
      <label>
        Code from the email
        <input
          data-testid="email-code"
          value={code}
          onChange={(e) => setCode(e.target.value)}
          inputMode="numeric"
          autoComplete="one-time-code"
          placeholder="1234 5678"
          maxLength={20}
          autoFocus
          required
        />
      </label>
      <div className="email-code-actions">
        <button type="submit" data-testid="email-code-submit" disabled={busy}>
          {submitLabel}
        </button>
        <button
          type="button"
          data-testid="email-resend"
          disabled={busy || wait > 0}
          onClick={() =>
            void run(async () => {
              await onResend();
              setCode("");
            }, "Too many emails were sent. Try again later.")
          }
        >
          {wait > 0 ? `Send again in ${wait} s` : "Send again"}
        </button>
      </div>
    </form>
  );
}
