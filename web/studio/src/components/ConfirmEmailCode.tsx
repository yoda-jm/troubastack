import { useState } from "react";
import { ApiError, api, type EmailRequest } from "../api";
import { EmailCode } from "./EmailCode";
import { ErrorBanner } from "./ErrorBanner";

/** ConfirmEmailCode confirms the signed-in person's own address (T213): a button that emails a code, then the field for
 *  it. `first` is a request already made (registration), which skips the button. `change`: the address is a new one,
 *  still to replace the account's (T215). */
export function ConfirmEmailCode({
  email,
  first,
  change = false,
  onConfirmed,
}: {
  email: string;
  first?: EmailRequest;
  change?: boolean;
  onConfirmed: () => void;
}) {
  const [sent, setSent] = useState(first ? { id: first.requestId, at: Date.now() } : null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function send() {
    const r = await api.requestEmailConfirm(change ? email : undefined);
    setSent({ id: r.requestId, at: Date.now() });
  }

  async function onSend() {
    setError(null);
    setBusy(true);
    try {
      await send();
    } catch (err) {
      setError(
        err instanceof ApiError && err.status === 429
          ? "Too many emails were sent. Wait a minute, then try again."
          : err instanceof ApiError
            ? err.message
            : "Failed to send the email",
      );
    } finally {
      setBusy(false);
    }
  }

  if (!sent) {
    return (
      <>
        <button type="button" data-testid="email-confirm" disabled={busy} onClick={() => void onSend()}>
          {busy ? "Sending…" : "Confirm this address"}
        </button>
        <ErrorBanner message={error} />
      </>
    );
  }
  return (
    <>
      <p className="muted">
        We sent a code to <strong>{email}</strong>. Check the spam folder too.
      </p>
      <EmailCode
        sentAt={sent.at}
        submitLabel="Confirm"
        onCode={async (code) => {
          await api.confirmEmail(sent.id, code);
          onConfirmed();
        }}
        onResend={send}
      />
    </>
  );
}
