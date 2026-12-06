/**
 * T212 — the chart / lyrics / tabs editor scrolls again, and Save is always in reach.
 *
 * The chart editor route inherited the annotation editor's full-bleed lock (100svh, overflow:hidden,
 * user-scalable=no) by accident — it is an ordinary long form with no inner scroll, so the lock cut off its
 * end and put Save, the format help and Transpose out of reach. This pins, on the laptop sizes VLL hit, that
 * the route is NOT full-bleed, the document scrolls, pinch-zoom is allowed, and the sticky action row keeps
 * Save on screen without scrolling to the end — on the dedicated route AND in the song's Details panel host.
 *
 * Mobile/touch sizes (800×1100, 390×844) are in chart-scroll.mobile.spec.ts. The song-editor routes staying
 * full-bleed (the unchanged side, which sabotage (c) reds) is pinned by fullbleed-editor-routes.spec.ts.
 */
import { test, expect, type Page } from "@playwright/test";
import {
  stamp,
  register,
  createBandAndOpen,
  createSongAndOpen,
  longChart,
  seedSavedChart,
} from "./setup-helpers";

const DESKTOP_SIZES = [
  { w: 1366, h: 768 },
  { w: 1280, h: 720 },
];

/** Save's box is fully within [0, viewportH] (never clipped off the top, never below the fold). */
async function expectSaveInViewport(page: Page, viewportH: number, when: string) {
  const b = await page.getByTestId("chart-save").boundingBox();
  expect(b, `Save must be rendered (${when})`).not.toBeNull();
  expect(b!.y, `Save top in view (${when})`).toBeGreaterThanOrEqual(-1);
  expect(b!.y + b!.height, `Save bottom in view (${when})`).toBeLessThanOrEqual(viewportH + 1);
}

test("route: not full-bleed, document scrolls, Save sticky, help reachable (T212)", async ({ page }) => {
  const { bandId, songId, chartId } = await seedSavedChart(page);
  const routeUrl = `/bands/${bandId}/songs/${songId}/chart/${chartId}`;
  const editor = page.getByTestId("chart-editor");

  for (const { w, h } of DESKTOP_SIZES) {
    await page.setViewportSize({ width: w, height: h });
    await page.goto(routeUrl);
    await expect(editor).toBeVisible();

    // The lock is gone: no .shell-fullbleed, the app navbar is back, pinch-zoom is allowed.
    await expect(page.locator(".shell-fullbleed")).toHaveCount(0);
    await expect(page.locator(".topbar")).toHaveCount(1);
    const viewport = await page.getAttribute('meta[name="viewport"]', "content");
    expect(viewport ?? "", `[${w}×${h}] viewport meta`).not.toContain("user-scalable=no");

    // The document scrolls (it did not, under the lock).
    expect(
      await page.evaluate(() => document.documentElement.scrollHeight > window.innerHeight),
      `[${w}×${h}] document overflows the viewport`,
    ).toBeTruthy();

    // Save is on screen at load (sticky), with scrollY still 0.
    expect(await page.evaluate(() => window.scrollY)).toBe(0);
    await expectSaveInViewport(page, h, `${w}×${h} at load`);

    // A wheel moves the document, and Save stays on screen at the end.
    await page.mouse.move(w / 2, h / 2);
    await page.mouse.wheel(0, h * 12);
    await page.waitForTimeout(150);
    expect(await page.evaluate(() => window.scrollY), `[${w}×${h}] wheel scrolled the page`).toBeGreaterThan(0);
    await expectSaveInViewport(page, h, `${w}×${h} at end`);

    // The format help opens and its last line clears ABOVE the sticky Save row (not hidden behind it).
    await editor.getByText("Chart format").click();
    await page.mouse.wheel(0, h * 12);
    await page.waitForTimeout(150);
    const pre = await editor.locator("details > pre").boundingBox();
    const bar = await page.getByTestId("chart-actions").boundingBox();
    expect(pre, `[${w}×${h}] help content`).not.toBeNull();
    expect(bar, `[${w}×${h}] action row`).not.toBeNull();
    expect(pre!.y + pre!.height, `[${w}×${h}] help end above Save row`).toBeLessThanOrEqual(bar!.y + 1);
    expect(pre!.y + pre!.height, `[${w}×${h}] help end in viewport`).toBeLessThanOrEqual(h + 1);

    // Clicking Save saves and returns to the reader's file (would throw if the row were covered/offscreen).
    await page.getByTestId("chart-save").click();
    await expect(page).toHaveURL(new RegExp(`/songs/${songId}\\?file=${chartId}$`));
  }
});

test("details panel host: the editor scrolls inside the panel, Save sticky at its bottom (T212)", async ({
  page,
}) => {
  await register(page, `t212d_${stamp()}`);
  await createBandAndOpen(page, `T212d ${stamp()}`);
  await createSongAndOpen(page, `T212d Song ${stamp()}`);

  for (const { w, h } of DESKTOP_SIZES) {
    await page.setViewportSize({ width: w, height: h });
    await page.reload();
    await page.getByTestId("my-files-edit").click();
    const panel = page.getByTestId("details-panel");
    await panel.getByTestId("new-text-chart").click();
    await panel.getByTestId("chart-source").fill(longChart());

    // The panel is a bounded overflow:auto scroll container; the editor overflows it.
    const panelBox = (await panel.boundingBox())!;
    expect(
      await panel.evaluate((el) => el.scrollHeight > el.clientHeight),
      `[${w}×${h}] details panel overflows (editor scrolls inside it)`,
    ).toBeTruthy();

    // Save is sticky at the panel's bottom — on screen within the panel's visible rect without scrolling.
    const save = panel.getByTestId("chart-save");
    const saveBox = (await save.boundingBox())!;
    expect(saveBox, `[${w}×${h}] Save rendered in panel`).not.toBeNull();
    expect(saveBox.y, `[${w}×${h}] Save below panel top`).toBeGreaterThanOrEqual(panelBox.y - 1);
    expect(saveBox.y + saveBox.height, `[${w}×${h}] Save within panel bottom`).toBeLessThanOrEqual(
      panelBox.y + panelBox.height + 1,
    );

    // The help's last line can be scrolled fully into the panel, clearing above the sticky Save.
    await panel.getByText("Chart format").click();
    await panel.evaluate((el) => el.scrollTo(0, el.scrollHeight));
    await page.waitForTimeout(150);
    const pre = (await panel.locator("details > pre").boundingBox())!;
    const bar = (await panel.getByTestId("chart-actions").boundingBox())!;
    expect(pre.y + pre.height, `[${w}×${h}] panel help end above Save`).toBeLessThanOrEqual(bar.y + 1);

    // And Save works from the panel (closes the editor back to the file list).
    await save.click();
    await expect(panel.getByTestId("chart-source")).toHaveCount(0);
  }
});
