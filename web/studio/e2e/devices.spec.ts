/** T214 — the profile lists where the account is logged in, and disconnects a device or all the others. */
import { type Browser, expect, test } from "@playwright/test";
import { stamp } from "./setup-helpers";

const FIREFOX = "Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0";
const TABLET =
  "Mozilla/5.0 (Linux; Android 13; SM-X200 Build/TP1A; wv) AppleWebKit/537.36 (KHTML, like Gecko) Version/4.0 Chrome/143.0.0.0 Safari/537.36";

async function logIn(browser: Browser, name: string, userAgent: string) {
  const page = await (await browser.newContext({ userAgent })).newPage();
  await page.goto("/login");
  await page.getByTestId("username").fill(name);
  await page.getByTestId("password").fill("secret123");
  await page.getByTestId("submit").click();
  await expect(page).toHaveURL(/\/bands$/);
  return page;
}

test("a device is disconnected from another one, then all the others", async ({ page, browser, request }) => {
  const name = `dev_${stamp()}`;
  await request.post("/api/auth/register", { data: { username: name, password: "secret123" } });
  const tablet = await logIn(browser, name, TABLET);
  const laptop = await logIn(browser, name, FIREFOX);

  await page.goto("/login");
  await page.getByTestId("username").fill(name);
  await page.getByTestId("password").fill("secret123");
  await page.getByTestId("submit").click();
  await expect(page).toHaveURL(/\/bands$/);
  await page.goto("/me");
  const rows = page.getByTestId("device");
  await expect(rows).toHaveCount(3);
  await expect(rows.nth(0)).toContainText("This device");
  await expect(rows.nth(0).getByTestId("device-disconnect")).toHaveCount(0);

  const lost = rows.filter({ hasText: "TroubaStage on SM-X200" });
  await lost.getByTestId("device-disconnect").click();
  await page.getByTestId("app-dialog-cancel").click();
  await expect(rows).toHaveCount(3);
  await lost.getByTestId("device-disconnect").click();
  await page.getByTestId("app-dialog-confirm").click();
  await expect(rows).toHaveCount(2);
  await tablet.goto("/me");
  await expect(tablet).toHaveURL(/\/login/);
  await laptop.goto("/me");
  await expect(laptop.getByTestId("devices")).toBeVisible();

  await expect(page.getByTestId("devices-disconnect-others")).toHaveCount(0); // one other left: its own button is enough
  for (let i = 0; i < 8; i++) {
    await request.post("/api/auth/login", { data: { username: name, password: "secret123" } });
  }
  await page.reload();
  await expect(rows).toHaveCount(8);
  await page.getByTestId("devices-all").click();
  await expect(rows).toHaveCount(10);
  await page.getByTestId("devices-disconnect-others").click();
  await expect(page.getByTestId("app-dialog")).toContainText("Disconnect the 9 other devices?");
  await page.getByTestId("app-dialog-confirm").click();
  await expect(rows).toHaveCount(1);
  await laptop.goto("/me");
  await expect(laptop).toHaveURL(/\/login/);
  await page.reload();
  await expect(rows).toHaveCount(1);
});
