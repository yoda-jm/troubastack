// T46: Studio embedded mode. The Android app hosts Studio in a WebView (I10, A06) and
// opts in via `?embedded=1` on the entry URL — a param, NOT the JS bridge, so the nav
// never flashes (the bridge handshake lands after first paint) and it's testable in
// plain Playwright. Persisted to sessionStorage so it survives SPA navigation (the param
// is only on the first load). When set we suppress the app topbar (its Bands/Invites/
// profile/Log out duplicate the app's own chrome and read as an embedded browser); and
// the Log out + account affordances go with it — the app owns the session it cookie-
// seeds, so an in-WebView logout would silently break it.
const EMBEDDED_KEY = "trouba_embedded";
export function studioEmbedded(): boolean {
  try {
    if (new URLSearchParams(window.location.search).get("embedded") === "1") {
      sessionStorage.setItem(EMBEDDED_KEY, "1");
    }
    return sessionStorage.getItem(EMBEDDED_KEY) === "1";
  } catch {
    return new URLSearchParams(window.location.search).get("embedded") === "1";
  }
}

// Read once at load too: the param is gone from the URL if the first page sends the person to /login.
studioEmbedded();
