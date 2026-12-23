import { useEffect, useState } from "react";
import { useLocation } from "react-router-dom";
import { api } from "../api";
import { PROJECT_PAGE_URL } from "../brand";
import { studioEmbedded } from "../embedded";
import { NO_APP_PARAM, appPath, openInAppUrl } from "../openInApp";

/**
 * "Open in TroubaStage" for an invitation or an email login (T213). On Android only (there is no app to open
 * elsewhere), and not inside the app's own Studio. `path` is what the app should open; nothing shows if it cannot.
 */
export function OpenInApp({ path }: { path: string | null }) {
  const missing = new URLSearchParams(useLocation().search).has(NO_APP_PARAM);
  const target = appPath(path);
  const show = target !== null && /Android/i.test(navigator.userAgent) && !studioEmbedded();
  const [download, setDownload] = useState(PROJECT_PAGE_URL);

  useEffect(() => {
    if (!show || !missing) return;
    let live = true;
    api.listApps().then(
      (apps) => {
        const android = apps.find((a) => a.platform === "android");
        if (live && android) setDownload(android.path);
      },
      () => {}, // no app served here: the project page has it
    );
    return () => {
      live = false;
    };
  }, [show, missing]);

  if (!show) return null;
  return (
    <div className="open-in-app">
      <a className="button" data-testid="open-in-app" href={openInAppUrl(target, window.location.href)}>
        Open in TroubaStage
      </a>
      {missing && (
        <p className="muted" data-testid="open-in-app-missing">
          TroubaStage is not installed on this device, or needs an update. <a href={download}>Get TroubaStage</a>
        </p>
      )}
    </div>
  );
}
