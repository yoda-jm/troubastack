/**
 * T212 (touch) — the chart editor scrolls and Save stays reachable on the phone/tablet sizes, under a REAL
 * finger (CDP touch events), not the wheel. Runs in the "mobile" project (isMobile + hasTouch, pointer:coarse);
 * the viewport is overridden per size. Desktop/laptop sizes are in chart-scroll.spec.ts.
 */
import { test, expect, type Page } from "@playwright/test";
import { stamp, register, createBandAndOpen, createSongAndOpen, longChart, seedSavedChart } from "./setup-helpers";

const TOUCH_SIZES = [
  { w: 800, h: 1100 },
  { w: 390, h: 844 },
];

// A real finger drag via CDP (same mechanism as lineups-sticky.mobile): wheel/scrollTo would hide the very
// regression — under the lock a finger did nothing.
async function touchDrag(page: Page, x0: number, y0: number, x1: number, y1: number) {
  const cdp = await page.context().newCDPSession(page);
  const steps = 24;
  await cdp.send("Input.dispatchTouchEvent", { type: "touchStart", touchPoints: [{ x: x0, y: y0 }] });
  for (let i = 1; i <= steps; i++) {
    await cdp.send("Input.dispatchTouchEvent", {
      type: "touchMove",
      touchPoints: [{ x: x0 + ((x1 - x0) * i) / steps, y: y0 + ((y1 - y0) * i) / steps }],
    });
    await page.waitForTimeout(16);
  }
  await page.waitForTimeout(150);
  await cdp.send("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] });
  await cdp.detach();
}

async function expectSaveInViewport(page: Page, viewportH: number, when: string) {
  const b = await page.getByTestId("chart-save").boundingBox();
  expect(b, `Save rendered (${when})`).not.toBeNull();
  expect(b!.y, `Save top in view (${when})`).toBeGreaterThanOrEqual(-1);
  expect(b!.y + b!.height, `Save bottom in view (${when})`).toBeLessThanOrEqual(viewportH + 1);
}

test("route on touch: finger-scrolls, Save stays on screen, help last line reachable, pinch allowed (T212)", async ({
  page,
}) => {
  const { bandId, songId, chartId } = await seedSavedChart(page);
  const routeUrl = `/bands/${bandId}/songs/${songId}/chart/${chartId}`;
  const editor = page.getByTestId("chart-editor");

  for (const { w, h } of TOUCH_SIZES) {
    await page.setViewportSize({ width: w, height: h });
    await page.goto(routeUrl);
    await expect(editor).toBeVisible();

    // Not full-bleed; pinch-zoom allowed (the lock set user-scalable=no — a reader couldn't even pinch out).
    await expect(page.locator(".shell-fullbleed")).toHaveCount(0);
    const viewport = await page.getAttribute('meta[name="viewport"]', "content");
    expect(viewport ?? "", `[${w}×${h}] viewport meta`).not.toContain("user-scalable=no");

    // The document overflows and Save is on screen at load.
    expect(
      await page.evaluate(() => document.documentElement.scrollHeight > window.innerHeight),
      `[${w}×${h}] document overflows`,
    ).toBeTruthy();
    expect(await page.evaluate(() => window.scrollY)).toBe(0);
    await expectSaveInViewport(page, h, `${w}×${h} at load`);

    // T212 review: the sticky row must stay compact — NOT the full-width column stack, which ran to ~26% of a
    // 390-tall screen (220px) and sat over the text while typing. The 2×2 row of ≥44px targets is ~16% in CI
    // (132px; ~13% locally — CI font metrics render the buttons taller), so the bound is 18%: comfortably above
    // the real row, comfortably below the 26% stack (the sabotage of re-stacking still reds here). Save stays
    // fully on screen.
    const rowH = (await page.getByTestId("chart-actions").boundingBox())!.height;
    expect(rowH, `[${w}×${h}] action row ≤ 18% of innerHeight`).toBeLessThanOrEqual(h * 0.18);

    // A finger drag UP scrolls the document (under the lock it moved nothing). Drag in the left page gutter,
    // over the scrollable document background — NOT over the textarea (which captures touch) or the sticky row.
    await touchDrag(page, 6, h * 0.82, 6, h * 0.18);
    expect(await page.evaluate(() => window.scrollY), `[${w}×${h}] finger drag scrolled`).toBeGreaterThan(0);
    await expectSaveInViewport(page, h, `${w}×${h} after drag`);

    // The format help opens and its last line can be brought fully above the sticky Save row.
    await editor.getByText("Chart format").click();
    await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight));
    await page.waitForTimeout(150);
    const pre = (await editor.locator("details > pre").boundingBox())!;
    const bar = (await page.getByTestId("chart-actions").boundingBox())!;
    expect(pre.y + pre.height, `[${w}×${h}] help end above Save row`).toBeLessThanOrEqual(bar.y + 1);
  }
});

test("details panel host on touch: editor scrolls inside the panel, Save reachable (T212)", async ({ page }) => {
  await register(page, `t212dm_${stamp()}`);
  await createBandAndOpen(page, `T212dm ${stamp()}`);
  await createSongAndOpen(page, `T212dm Song ${stamp()}`);

  for (const { w, h } of TOUCH_SIZES) {
    await page.setViewportSize({ width: w, height: h });
    await page.reload();
    await page.getByTestId("my-files-edit").click();
    const panel = page.getByTestId("details-panel");
    await panel.getByTestId("new-text-chart").click();
    await panel.getByTestId("chart-source").fill(longChart());

    expect(
      await panel.evaluate((el) => el.scrollHeight > el.clientHeight),
      `[${w}×${h}] details panel overflows (editor scrolls inside it)`,
    ).toBeTruthy();

    const panelBox = (await panel.boundingBox())!;
    const saveBox = (await panel.getByTestId("chart-save").boundingBox())!;
    expect(saveBox, `[${w}×${h}] Save rendered`).not.toBeNull();
    expect(saveBox.y + saveBox.height, `[${w}×${h}] Save within panel bottom`).toBeLessThanOrEqual(
      panelBox.y + panelBox.height + 1,
    );
    expect(saveBox.y, `[${w}×${h}] Save below panel top`).toBeGreaterThanOrEqual(panelBox.y - 1);
  }
});
