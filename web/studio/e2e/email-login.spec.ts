/**
 * T213 — log in by email. The default core has the option off, so the "off" test uses it as every other spec does.
 * The others run against the second core of playwright.config.ts, which has it on and sends to the SMTP server below.
 */
import { createServer, type Server, type Socket } from "node:net";
import { type Page, expect, test } from "@playwright/test";
import { stamp } from "./setup-helpers";

const EMAIL_CORE = `http://localhost:${process.env.E2E_EMAIL_CORE_PORT ?? "8092"}`;
const MAIL_ONLY_CORE = `http://localhost:${process.env.E2E_MAIL_ONLY_CORE_PORT ?? "8094"}`;
const SMTP_PORT = Number(process.env.E2E_SMTP_PORT ?? "8093");

type Mail = { to: string; code: string; link: string };
const mails: Mail[] = [];
let smtp: Server;

/** Just enough SMTP to accept a message and read its plain-text part. */
function serve(sock: Socket) {
  let buf = "";
  let to = "";
  let data: string | null = null;
  sock.on("error", () => {});
  sock.write("220 e2e\r\n");
  sock.on("data", (chunk) => {
    buf += chunk.toString("utf8");
    for (let i = buf.indexOf("\r\n"); i >= 0; i = buf.indexOf("\r\n")) {
      const line = buf.slice(0, i);
      buf = buf.slice(i + 2);
      if (data !== null) {
        if (line !== ".") {
          data += line + "\n";
          continue;
        }
        const text = data.replace(/=\n/g, "").replace(/=3D/g, "=");
        mails.push({
          to,
          code: (/\b(\d{4}) (\d{4})\b/.exec(text) ?? []).slice(1).join(""),
          link: /\/login-email\/[\w-]+/.exec(text)?.[0] ?? "",
        });
        data = null;
        sock.write("250 ok\r\n");
      } else if (/^RCPT/i.test(line)) {
        to = /<(.*?)>/.exec(line)?.[1] ?? "";
        sock.write("250 ok\r\n");
      } else if (/^DATA/i.test(line)) {
        data = "";
        sock.write("354 go\r\n");
      } else if (/^QUIT/i.test(line)) {
        sock.end("221 bye\r\n");
      } else sock.write("250 ok\r\n");
    }
  });
}

test.beforeAll(async () => {
  smtp = createServer(serve);
  await new Promise<void>((ok) => smtp.listen(SMTP_PORT, "127.0.0.1", ok));
});
test.afterAll(async () => {
  await new Promise((ok) => smtp.close(ok));
});

async function mailTo(address: string, n = 1): Promise<Mail> {
  await expect.poll(() => mails.filter((m) => m.to === address).length).toBe(n);
  return mails.filter((m) => m.to === address)[n - 1];
}

/** Point this page's API at the core that has email login on (or, T216, that takes no password). */
async function emailOn(page: Page, core = EMAIL_CORE) {
  await page.route("**/api/**", (route) => {
    const u = new URL(route.request().url());
    return u.pathname.startsWith("/api/") ? route.continue({ url: core + u.pathname + u.search }) : route.fallback();
  });
}

async function fillRegister(page: Page, name: string) {
  await page.getByTestId("username").fill(name);
  await page.getByTestId("email").fill(`${name}@example.org`);
  await page.getByTestId("password").fill("secret123");
  await page.getByTestId("submit").click();
}

/** A code that is not this one. */
function wrong(code: string) {
  return (code[0] === "0" ? "1" : "0") + code.slice(1);
}

test("option off: login, registration and profile show nothing about it", async ({ page }) => {
  const name = `off_${stamp()}`;
  const asked = page.waitForResponse("**/api/auth/methods");
  await page.goto("/login");
  expect(await (await asked).json()).toEqual({ password: true, email: false });
  await expect(page.getByTestId("submit")).toBeVisible();
  await expect(page.getByTestId("email-login")).toHaveCount(0);

  await page.goto("/register");
  await fillRegister(page, name);
  await expect(page).toHaveURL(/\/bands$/);
  await page.goto("/me");
  await expect(page.getByTestId("profile-email")).toHaveValue(`${name}@example.org`);
  await expect(page.getByTestId("email-access")).toHaveCount(0);
});

test.describe.serial("with the option on", () => {
  // The server sends one email a minute to an account. The accounts confirmed by the first two tests log in in the
  // last two, so the whole file waits for that minute once.
  const linkUser = `link_${stamp()}`;
  const codeUser = `code_${stamp()}`;
  let confirmedAt = 0;
  const minuteOver = async (page: Page) => page.waitForTimeout(Math.max(0, confirmedAt + 61_000 - Date.now()));

  test("a new account confirms its address with the code", async ({ page }) => {
    await emailOn(page);
    await page.goto("/register?next=%2Finvites");
    await fillRegister(page, linkUser);
    const mail = await mailTo(`${linkUser}@example.org`);
    expect(mail.link).toBe(""); // a confirmation carries a code only

    await page.getByTestId("email-code").fill(wrong(mail.code));
    await page.getByTestId("email-code-submit").click();
    await expect(page.getByText("This code is wrong or no longer valid.")).toBeVisible();
    await page.getByTestId("email-code").fill(`${mail.code.slice(0, 4)} ${mail.code.slice(4)}`); // as the email shows it
    await page.getByTestId("email-code-submit").click();
    await expect(page).toHaveURL(/\/invites$/);
    await page.goto("/me");
    await expect(page.getByTestId("email-confirmed")).toContainText(`${linkUser}@example.org`);
  });

  test("an address added in the profile is confirmed there", async ({ page }) => {
    await emailOn(page);
    await page.goto("/register");
    await page.getByTestId("username").fill(codeUser);
    await page.getByTestId("password").fill("secret123");
    await page.getByTestId("submit").click();
    await expect(page).toHaveURL(/\/bands$/); // no address, no code step
    await page.goto("/me");
    await expect(page.getByTestId("profile-email")).toBeVisible();
    await expect(page.getByTestId("email-access")).toHaveCount(0);
    await page.getByTestId("profile-email").fill(`${codeUser}@example.org`);
    await page.getByTestId("profile-save").click();
    await page.getByTestId("email-confirm").click();
    const mail = await mailTo(`${codeUser}@example.org`);
    await page.getByTestId("email-code").fill(mail.code);
    await page.getByTestId("email-code-submit").click();
    await expect(page.getByTestId("email-confirmed")).toContainText(`${codeUser}@example.org`);
    confirmedAt = Date.now();
  });

  test("the code step can be skipped, and a second email too soon is refused", async ({ page }) => {
    await emailOn(page);
    await page.goto("/register");
    await fillRegister(page, `skip_${stamp()}`);
    await page.getByTestId("confirm-skip").click();
    await expect(page).toHaveURL(/\/bands$/);
    await page.goto("/me");
    await page.getByTestId("email-confirm").click();
    await expect(page.getByText("Too many emails were sent.")).toBeVisible();
  });

  test("the link logs in once, and only when clicked", async ({ page }) => {
    test.setTimeout(100_000);
    await minuteOver(page);
    await emailOn(page);
    await page.goto("/me"); // signed out: the way back must survive the login
    await expect(page).toHaveURL(/\/login\?next=%2Fme$/);
    await page.getByTestId("email-login").click();
    await page.getByTestId("email-login-address").fill(`${linkUser}@example.org`);
    await page.getByTestId("email-login-send").click();
    const mail = await mailTo(`${linkUser}@example.org`, 2);

    await page.goto(mail.link);
    await expect(page.getByTestId("email-link-login")).toHaveText(`Log in as @${linkUser}`);
    await page.reload(); // a visit, like a mail scanner's, does not use it
    await page.getByTestId("email-link-login").click();
    await expect(page).toHaveURL(/\/me$/);
    await expect(page.getByTestId("email-confirmed")).toBeVisible();
    await page.context().clearCookies();
    await page.goto(mail.link);
    await expect(page.getByTestId("email-link-gone")).toBeVisible();
  });

  test("the code logs in, even after going back to the address", async ({ page }) => {
    test.setTimeout(100_000);
    await minuteOver(page);
    await emailOn(page);
    await page.goto("/login");
    await page.getByTestId("email-login").click();
    await page.getByTestId("email-login-address").fill(`${codeUser}@example.org`);
    await page.getByTestId("email-login-send").click();
    const mail = await mailTo(`${codeUser}@example.org`, 2);
    await expect(page.getByTestId("email-resend")).toBeDisabled();
    // Asking again within the minute sends nothing, so it must keep the request this email belongs to.
    await page.getByTestId("email-login-other").click();
    await page.getByTestId("email-login-send").click();
    await expect(page.getByTestId("email-code")).toBeVisible();
    // The same after the password form, and after a reload (a phone drops the page while the email is read).
    for (const detour of [() => page.getByTestId("password-login").click(), () => page.reload()]) {
      await detour();
      await page.getByTestId("email-login").click();
      await page.getByTestId("email-login-address").fill(`${codeUser}@example.org`);
      await page.getByTestId("email-login-send").click();
      await expect(page.getByTestId("email-code")).toBeVisible();
    }
    await page.getByTestId("email-code").fill(mail.code);
    await page.getByTestId("email-code-submit").click();
    await expect(page).toHaveURL(/\/bands$/);
    expect(await page.evaluate(() => Object.keys(sessionStorage).filter((k) => k.includes("email")))).toEqual([]);
  });
});

test("an account made by email alone, its code typed after a reload, and its address changed", async ({ page, browser }) => {
  const name = `mail_${stamp()}`;
  const first = `${name}@example.org`;
  await emailOn(page);
  await page.goto("/register?next=%2Finvites");
  await expect(page.getByText("Password (optional)")).toBeVisible();
  await page.getByTestId("username").fill(`${name}x`);
  await page.getByTestId("submit").click(); // neither a password nor an address
  await expect(page.getByTestId("submit")).toBeVisible();
  await page.getByTestId("email").fill(first);
  await page.getByTestId("submit").click();
  const mail = await mailTo(first);
  expect(mail.link).toBe("");
  await expect(page.getByTestId("register-sent")).toContainText(`@${name}x`);

  // Second thoughts within the minute: said, not silently ignored. Unchanged details go back to the code.
  await page.getByTestId("register-change").click();
  await page.getByTestId("username").fill(name);
  await page.getByTestId("submit").click();
  await expect(page.getByText("An email was just sent to this address.")).toBeVisible();
  await page.getByTestId("username").fill(`${name}x`);
  await page.getByTestId("submit").click();
  await expect(page.getByTestId("email-code")).toBeVisible();
  await page.reload();
  await page.getByTestId("email-code").fill(mail.code);
  await page.getByTestId("email-code-submit").click();
  await expect(page).toHaveURL(/\/invites$/);

  await page.goto("/me");
  await expect(page.getByTestId("email-confirmed")).toContainText(first);
  await expect(page.getByTestId("pw-current")).toHaveCount(0);
  await page.getByTestId("profile-email").fill("");
  await page.getByTestId("profile-save").click();
  await expect(page.getByText("must be confirmed before it replaces it")).toBeVisible();
  await page.getByTestId("profile-email").fill(`new_${first}`);
  await page.getByTestId("profile-save").click();
  const change = await mailTo(`new_${first}`);
  await expect(page.getByTestId("email-confirmed")).toContainText(first);
  await page.getByTestId("email-change").getByTestId("email-code").fill(change.code);
  await page.getByTestId("email-change").getByTestId("email-code-submit").click();
  await expect(page.getByTestId("email-confirmed")).toContainText(`new_${first}`);
  await mailTo(first, 2); // the old address is told

  // The username is taken now.
  const other = await (await browser.newContext()).newPage();
  await emailOn(other);
  await other.goto("/register");
  await other.getByTestId("username").fill(`${name}x`);
  await other.getByTestId("email").fill(`other_${first}`);
  await other.getByTestId("submit").click();
  await expect(other.getByText("username taken")).toBeVisible();
});

test("a server without passwords shows none, from registering to the members of a band", async ({ page }) => {
  const name = `only_${stamp()}`;
  const address = `${name}@example.org`;
  await emailOn(page, MAIL_ONLY_CORE);
  await page.goto("/register");
  await page.getByTestId("username").fill(name);
  await expect(page.locator("input[type=password]")).toHaveCount(0);
  await page.getByTestId("email").fill(address);
  await page.getByTestId("submit").click();
  await page.getByTestId("email-code").fill((await mailTo(address)).code);
  await page.getByTestId("email-code-submit").click();
  await expect(page).toHaveURL(/\/bands$/);

  await page.goto("/me");
  await expect(page.getByTestId("email-confirmed")).toBeVisible();
  await expect(page.locator("input[type=password]")).toHaveCount(0);
  const band = await (await page.request.post(`${MAIL_ONLY_CORE}/api/bands`, { data: { name: "Band" } })).json();
  const asked = page.waitForResponse("**/api/auth/methods");
  await page.goto(`/bands/${band.band.id}`);
  await asked;
  await expect(page.getByTestId("member-row")).toHaveCount(1);
  await expect(page.getByTestId("reset-password")).toHaveCount(0);

  await page.context().clearCookies();
  await page.goto("/login");
  await expect(page.getByTestId("email-login-address")).toBeVisible();
  await expect(page.locator("input[type=password]")).toHaveCount(0);
  await expect(page.getByTestId("password-login")).toHaveCount(0);
});

test("without passwords, someone with no confirmed address is told how to get in (T219)", async ({ page }) => {
  await emailOn(page, MAIL_ONLY_CORE);
  await page.goto("/login");
  await expect(page.getByTestId("email-login-help")).toContainText("ask the person who runs this server");
  await page.getByTestId("email-login-address").fill(`nobody_${stamp()}@example.org`);
  await page.getByTestId("email-login-send").click();
  await expect(page.getByTestId("email-login-sent")).toBeVisible();
  await expect(page.getByTestId("email-login-help")).toBeVisible();

  // Let in by the operator's link.
  const me = { id: "u", username: "ann", displayName: "Ann", avatarKind: "" };
  let email = "";
  await page.route("**/api/me", (route) => route.fulfill({ json: { user: { ...me, email }, emailVerified: false, hasPassword: false } }));
  await page.goto("/me");
  await expect(page.getByTestId("email-unconfirmed")).toContainText("no email address. Next time, you will need a new login link");
  await expect(page.getByTestId("email-confirm")).toHaveCount(0);
  email = "ann@example.org";
  await page.reload();
  await expect(page.getByTestId("email-unconfirmed")).toContainText("Next time, you will need a new login link");
  await expect(page.getByTestId("email-confirm")).toBeVisible();
});

test("a server with neither passwords nor emails says so", async ({ page }) => {
  await page.route("**/api/auth/methods", (route) => route.fulfill({ json: { password: false, email: false } }));
  for (const path of ["/login", "/register"]) {
    await page.goto(path);
    await expect(page.getByTestId("no-login")).toBeVisible();
    await expect(page.locator("form")).toHaveCount(0);
  }
});

test("an unknown address gets the same screen, and no email", async ({ page }) => {
  const address = `nobody_${stamp()}@example.org`;
  await emailOn(page);
  await page.goto("/login");
  await page.getByTestId("email-login").click();
  await page.getByTestId("email-login-address").fill(address);
  await page.getByTestId("email-login-send").click();
  await expect(page.getByTestId("email-login-sent")).toContainText(address);
  await page.waitForTimeout(500);
  expect(mails.filter((m) => m.to === address)).toEqual([]);
  await page.getByTestId("password-login").click();
  await expect(page.getByTestId("password")).toBeVisible();
});
