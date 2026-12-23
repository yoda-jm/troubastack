/** The Android app's id (app/androidApp). */
const APP_ID = "com.troubastack.app";

/** Set on the address the browser falls back to, so the page can say that nothing opened. */
export const NO_APP_PARAM = "noapp";

/** The path the app can open among the ones Studio knows: an invitation or an email login. Null for anything else.
 *  `path` can come from ?next=, so it is matched whole, query aside, before it goes into an intent. */
export function appPath(path: string | null | undefined): string | null {
  return /^\/(?:join|login-email)\/[A-Za-z0-9_-]+(?=\/?(?:[?#]|$))/.exec(path ?? "")?.[0] ?? null;
}

/**
 * An Android `intent:` address that opens `path` of this server in TroubaStage (T213). Since Android 12 a plain link
 * to a domain the app is not approved for always opens in the browser, and no band server is approved; naming the app
 * is what still works, from a tap on a page. Without the app (or with one too old for this path) the browser goes to
 * `here`, marked with NO_APP_PARAM.
 */
export function openInAppUrl(path: string, here: string): string {
  const page = new URL(here);
  const fallback = new URL(page);
  fallback.searchParams.set(NO_APP_PARAM, "1");
  return (
    `intent://${page.host}${path}#Intent;scheme=${page.protocol.replace(":", "")};package=${APP_ID};` +
    `S.browser_fallback_url=${encodeURIComponent(fallback.href)};end`
  );
}
