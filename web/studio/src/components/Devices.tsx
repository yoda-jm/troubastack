import { useCallback, useEffect, useState } from "react";
import { ApiError, api, type Device } from "../api";
import { useDialogs } from "./Dialog";
import { ErrorBanner } from "./ErrorBanner";

/** How many devices show before "Show all": an old account can have hundreds of forgotten sessions. */
const SHOWN = 8;

const day = (iso: string) => new Date(iso).toLocaleDateString();

/** The server notes a use once an hour at most, so nothing finer than the hour is claimed. */
function lastUsed(d: Device) {
  if (d.current) return "This device";
  if (!d.lastSeenAt) return "Last use unknown";
  const hours = Math.floor((Date.now() - new Date(d.lastSeenAt).getTime()) / 3_600_000);
  if (hours < 2) return "Used recently";
  if (hours < 24) return `Used ${hours} hours ago`;
  return `Last used ${day(d.lastSeenAt)}`;
}

/** Devices (T214) lists where this account is logged in, and disconnects the ones its owner picks. */
export function Devices() {
  const { confirm } = useDialogs();
  const [devices, setDevices] = useState<Device[] | null>(null);
  const [all, setAll] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => setDevices(await api.listDevices()), []);

  useEffect(() => {
    load().catch(() => setError("Could not load your devices."));
  }, [load]);

  async function disconnect(title: string, action: () => Promise<void>) {
    const ok = await confirm({
      title,
      body: "Logging in again will be needed there. Concerts already downloaded in TroubaStage stay available.",
      confirmLabel: "Disconnect",
      danger: true,
    });
    if (!ok) return;
    setError(null);
    setBusy(true);
    try {
      await action().catch((err) => {
        // Already gone: disconnected from elsewhere meanwhile. The fresh list says so.
        if (!(err instanceof ApiError && err.status === 404)) throw err;
      });
      await load();
    } catch {
      setError("The server did not answer. Try again.");
    } finally {
      setBusy(false);
    }
  }

  const others = devices?.filter((d) => !d.current).length ?? 0;
  return (
    <section className="card devices" data-testid="devices">
      <h2>Your devices</h2>
      <p className="muted">Where your account is logged in. Disconnect the ones you no longer use or do not recognize.</p>
      <ErrorBanner message={error} />
      <ul>
        {devices?.slice(0, all ? undefined : SHOWN).map((d) => (
          <li key={d.id} data-testid="device">
            <div>
              <strong>{d.device || "Unknown device"}</strong>
              <p className="muted">
                {lastUsed(d)} · logged in {day(d.createdAt)}
              </p>
            </div>
            {!d.current && (
              <button
                type="button"
                className="ghost-btn btn-sm"
                data-testid="device-disconnect"
                disabled={busy}
                onClick={() => void disconnect(`Disconnect ${d.device || "this unknown device"}?`, () => api.disconnectDevice(d.id))}
              >
                Disconnect
              </button>
            )}
          </li>
        ))}
      </ul>
      <div className="devices-actions">
        {devices && !all && devices.length > SHOWN && (
          <button type="button" className="ghost-btn btn-sm" data-testid="devices-all" onClick={() => setAll(true)}>
            Show all {devices.length}
          </button>
        )}
        {others > 1 && (
          <button
            type="button"
            className="ghost-btn btn-sm"
            data-testid="devices-disconnect-others"
            disabled={busy}
            onClick={() => void disconnect(`Disconnect the ${others} other devices?`, api.disconnectOtherDevices)}
          >
            Disconnect all the others
          </button>
        )}
      </div>
    </section>
  );
}
