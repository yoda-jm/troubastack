# T212 — The lyrics and tabs editor scrolls again, and Save is always in reach

Spec: Fable, 2026-12-06. Lane: **web-core**, one stage. Mobile checks it in the app's WebView before it lands.
This comes **before T211 stage 3**: right now it blocks editing.

## Why (VLL, 2026-12-06)

> "when editing the lyrics (or tabs, or ...), the global scrolling is not active and we cannot see the save button
> (or reach it) or the help without zooming out a lot (and things are not readable). This is both on laptop and
> inside the app troubastudio"

## What is wrong (measured 2026-12-06, build 2e57b7ed, throwaway core, invented 54-line chart)

The chart editor route `/bands/:bandId/songs/:songId/chart/:fileId` cannot scroll.

| Viewport | Document scroll height | Wheel moves the page | Save / Preview / Transpose / Back row |
|---|---|---|---|
| 1366×768 laptop | 768 (= window) | no, scrollY stays 0 | top at 759: 9 px visible, unusable |
| 800×1100 touch | 1100 (= window) | no | top at 939 |

- The "Chart format" help sits just above that row. Opened, it grows past the window bottom and cannot be read.
- The page also gets `user-scalable=no`, so in the app the reader cannot even pinch out.

## Why it is like this, and why that reason does not hold

- **The lock is for the annotation editor.** `isFullbleedPath` (`web/studio/src/routes.tsx`) drives
  `.shell-fullbleed` and `body:has(.shell-fullbleed)` (`styles.css`, T48). Together they pin the document to
  `100svh`, hide its overflow and clamp pinch-zoom.
  - That is right for the annotation editor: a canvas with floating top and bottom pills, which must never let
    the document scroll.
- **The chart editor got it by accident.** It inherited the lock in T105 because the old path regex matched
  `/songs/:id` by prefix. T184 then kept it on purpose, to preserve existing behaviour, and the reviewer (me)
  approved that without checking that this page could live without scrolling.
- **It cannot.** The chart page is an ordinary long form: a header, a textarea with a min-height of 22rem,
  the format help, the transpose form and the action row. It has no inner scroll container, so locking the
  document cuts off its end.

## What to build

1. **Only the annotation editor is full-bleed.**
   - Give each `EDITOR_ROUTES` entry an explicit `fullbleed` flag: true for the two song-editor routes, false for
     the chart route. `isFullbleedPath` reads the flag, so it is still one table the router and the shell share.
     Do not go back to a second list.
   - The chart route then behaves like any other Studio page: the document scrolls, pinch-zoom works, and the app
     navbar is shown.
   - Update the T184 comment in `routes.tsx` that says the chart editor is full-bleed deliberately, and say why
     it no longer is.
2. **Save is always reachable without scrolling to the end.**
   - Pin the action row (Save chart / Preview / Transpose… / Back to song) to the bottom of the window with
     `position: sticky; bottom: 0`, on an opaque surface with a top border.
   - It must never cover the last lines of the textarea or the help when they are scrolled to; give the page
     enough bottom padding.
   - On a narrow screen the row may wrap, but it stays one sticky block.
3. **The same editor in the song's Details panel.** It is reached via a new chart, or "Lyrics import" →
   `SongDetails` → `ChartEditor`, and runs inside the full-bleed song editor, whose `.details-section` is
   `overflow: hidden`.
   - Measure it at the sizes below.
   - If Save or the help is out of reach there too, fix it in this task: the editor's container scrolls inside
     its panel, and the action row is sticky at that container's bottom.
   - If it is fine, say so, with the numbers, in the gate entry.
4. **The keyboard in the app.** The app's WebView uses adjustPan: `innerHeight` does not shrink when the
   keyboard opens, only `visualViewport` does.
   - A `bottom: 0` sticky row therefore sits under the keyboard while you type. That is acceptable:
     - with the keyboard up, the textarea's caret line must stay visible, and the browser does this on its own
       once the document can scroll;
     - with the keyboard down, Save is on screen.
   - Do not add visualViewport code for this task unless mobile's check shows the caret hidden.

## Tests (Playwright, the desktop and mobile projects)

Pin all of this at **1366×768**, **1280×720**, **800×1100 touch** and **390×844 touch**, with a chart long enough
to overflow (60 lines or more), on the route page and in the Details-panel host:

- `chart-save` is fully inside the viewport at load and after scrolling to the end, and clicking it saves.
- The format help, opened, can be scrolled fully into view, and its last line is visible.
- The document scrolls on the chart route (`scrollHeight > innerHeight`; the wheel or a touch drag moves `scrollY`).
- The chart route has no `.shell-fullbleed`, and the viewport meta has no `user-scalable=no` there.
- **Unchanged:** both song-editor routes still have `.shell-fullbleed`, the pills sit where T184's test pins them,
  and the document does not scroll.

**Sabotages to report in the gate entry** (each must turn a test red):

- (a) the chart route back to `fullbleed: true`;
- (b) the sticky row removed;
- (c) the song-editor routes set to `fullbleed: false`.

## Mobile app check (before landing)

On the emulator with the presented build, open a long chart in the app's editor.

| Keyboard | What must hold |
|---|---|
| Down | Save is on screen; the page scrolls to the help's end; pinch-zoom works |
| Up (tap in the text near the bottom) | the caret line stays visible; the page does not jump the navbar away permanently |

Report the numbers: `innerHeight`, `visualViewport.height`, Save's rectangle, and the caret's line rectangle.

## Not in scope

- The annotation editor's layout.
- The chart dialect.
- Any change to what Save does.
