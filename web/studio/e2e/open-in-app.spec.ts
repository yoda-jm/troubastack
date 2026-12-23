/** T213 — "Open in TroubaStage" on an invitation: Android only, and never inside the app's own Studio. The tap itself
 *  needs a real Android; here it is the address of the link that counts. */
import { devices, expect, test, type Page } from "@playwright/test";
import { createBandAndOpen, register, stamp } from "./setup-helpers";

const ANDROID = devices["Pixel 7"].userAgent;

async function invite(page: Page): Promise<string> {
  await register(page, `inv_${stamp()}`);
  const { id } = await createBandAndOpen(page, `Band ${stamp()}`);
  const res = await page.request.post(`/api/bands/${id}/invite-links`, { data: { role: "member", expiresInHours: 0, maxUses: 0 } });
  const link = (await res.json()) as { token: string };
  return `/join/${link.token}`;
}

test("an invitation on Android offers the app, before and after logging in, and says when it is missing", async ({ page, browser, baseURL }) => {
  const path = await invite(page);
  const host = new URL(baseURL!).host;
  const phone = await browser.newPage({ userAgent: ANDROID, baseURL });

  await phone.goto(path); // signed out: the login page
  await expect(phone).toHaveURL(/\/login\?next=/);
  const intent = `intent://${host}${path}#Intent;scheme=http;package=com.troubastack.app;S.browser_fallback_url=`;
  await expect(phone.getByTestId("open-in-app")).toHaveAttribute("href", new RegExp("^" + intent.replace(/[/.?*+^$()|[\]{}]/g, "\\$&")));
  await expect(phone.getByTestId("open-in-app-missing")).toHaveCount(0);
  await phone.getByRole("link", { name: "Register" }).click();
  await expect(phone.getByTestId("open-in-app")).toBeVisible();

  // What the browser does without the app: it goes to the fallback address.
  const href = (await phone.getByTestId("open-in-app").getAttribute("href"))!;
  await phone.goto(decodeURIComponent(/browser_fallback_url=([^;]+)/.exec(href)![1]));
  await expect(phone.getByTestId("open-in-app-missing")).toBeVisible();

  await register(phone, `guest_${stamp()}`);
  await expect(phone.getByTestId("open-in-app")).toHaveCount(0); // nothing to open from here
  await phone.goto(path);
  await expect(phone.getByTestId("join-accept")).toBeVisible();
  await expect(phone.getByTestId("open-in-app")).toBeVisible();
  await phone.goto(`${path}?embedded=1`); // the app's own Studio
  await expect(phone.getByTestId("join-accept")).toBeVisible();
  await expect(phone.getByTestId("open-in-app")).toHaveCount(0);
  await phone.close();
});

test("elsewhere, and on a plain login, nothing changes", async ({ page, browser, baseURL }) => {
  const path = await invite(page);
  await page.goto(path);
  await expect(page.getByTestId("join-accept")).toBeVisible();
  await expect(page.getByTestId("open-in-app")).toHaveCount(0);
  const phone = await browser.newPage({ userAgent: ANDROID, baseURL });
  await phone.goto("/login");
  await expect(phone.getByTestId("submit")).toBeVisible();
  await expect(phone.getByTestId("open-in-app")).toHaveCount(0);
  await phone.close();
});
