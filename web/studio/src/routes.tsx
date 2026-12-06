// The editor routes are the ONE place the router and the shell agree on. App.tsx mounts these <Route>s and
// Shell.tsx derives the full-bleed / pinch-clamp decision from the SAME entries (isFullbleedPath), so a route
// is mounted and full-bleed from a single entry — there is no second list to keep in step.
//
// This is the T175→T184 bug made impossible by construction, not merely discouraged: T175 added the setlist
// editor route and a path regex in Shell did not learn about it, so the editor opened from a setlist kept the
// app navbar and its bars drifted off the viewport. Adding a fourth editor route now is one entry below that
// both surfaces read.
import { lazy } from "react";
import type { ReactElement } from "react";
import { matchPath } from "react-router-dom";

// T112: the annotation editor + its chart-editor route pull in pdf.js and the whole drawing canvas — ~half
// the bundle, and code nobody reaching /login needs. Lazy, so an editor route loads it only when visited.
const SongEditor = lazy(() => import("./pages/SongEditor").then((m) => ({ default: m.SongEditor })));
const ChartEditorPage = lazy(() =>
  import("./pages/ChartEditorPage").then((m) => ({ default: m.ChartEditorPage })),
);

export const SONG_EDITOR_PATH = "/bands/:bandId/songs/:songId";
// T175 ⟨D5⟩ — the SAME editor, addressed through the setlist the reader came from, so Back is the path minus
// its last two segments. The flat route stays permanently (the song's canonical address, what the band list
// links to, every existing bookmark). Two routes, one component, on purpose.
export const SONG_EDITOR_VIA_SETLIST_PATH = "/bands/:bandId/setlists/:setlistId/songs/:songId";
export const CHART_EDITOR_PATH = "/bands/:bandId/songs/:songId/chart/:fileId";

/** The editor route table: path + the element to mount + whether the route is FULL-BLEED. App mounts these;
 *  isFullbleedPath reads the `fullbleed` flag, so router and shell still share ONE table — no second list to
 *  drift (the T175→T184 lesson).
 *
 *  T212: the chart editor is NOT full-bleed. It inherited the lock by accident — T105's path regex matched
 *  /songs/:id by prefix — and T184 kept it on purpose to preserve behaviour, which I (the reviewer) approved
 *  without checking the page could live without scrolling. It cannot: it is an ordinary long form (header,
 *  textarea, format help, transpose, action row) with no inner scroll container, so the 100svh overflow:hidden
 *  lock cut off its end and put Save out of reach. Only the annotation song editor — a canvas with floating top
 *  and bottom pills that must never scroll the document — is full-bleed. */
export const EDITOR_ROUTES: { path: string; element: ReactElement; fullbleed: boolean }[] = [
  { path: SONG_EDITOR_PATH, element: <SongEditor />, fullbleed: true },
  { path: SONG_EDITOR_VIA_SETLIST_PATH, element: <SongEditor />, fullbleed: true },
  { path: CHART_EDITOR_PATH, element: <ChartEditorPage />, fullbleed: false },
];

/** True iff `pathname` is a FULL-BLEED editor route — the flagged entries in EDITOR_ROUTES, the same table App
 *  mounts. Drives .shell-fullbleed and the user-scalable=no viewport clamp, so the chart route (fullbleed:false)
 *  is an ordinary scrollable, pinch-zoomable Studio page that keeps the navbar. */
export function isFullbleedPath(pathname: string): boolean {
  return EDITOR_ROUTES.some((r) => r.fullbleed && matchPath(r.path, pathname) != null);
}

/** True iff `pathname` is the band Line-ups route (T211). The ONE predicate Shell and BandLayout share for the
 *  fill frame, via matchPath (not endsWith) so a trailing slash — `/bands/x/lineups/`, which React Router still
 *  routes to Lineups — sets the frame on BOTH surfaces, not neither (it rendered the grid box at 0 px). */
export function isLineupsPath(pathname: string): boolean {
  return matchPath("/bands/:bandId/lineups", pathname) != null;
}
