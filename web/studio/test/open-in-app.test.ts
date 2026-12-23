import { describe, expect, it } from "vitest";
import { appPath, openInAppUrl } from "../src/openInApp";

describe("appPath", () => {
  it("knows an invitation and an email login, query aside", () => {
    expect(appPath("/join/T-0k_en")).toBe("/join/T-0k_en");
    expect(appPath("/join/abc?noapp=1")).toBe("/join/abc");
    expect(appPath("/login-email/abc")).toBe("/login-email/abc");
  });
  it("refuses everything else, and anything that could add to the intent", () => {
    for (const p of ["/bands", "/join/", "/join", "/join/a/b", "//evil/join/a", "/join/a;package=x", "/join/a%23Intent", "x/join/a", "", null, undefined])
      expect(appPath(p)).toBeNull();
  });
});

describe("openInAppUrl", () => {
  it("names the app, keeps the server's scheme and port, and falls back to this page, marked", () => {
    expect(openInAppUrl("/join/abc", "http://band.example:8080/login?next=%2Fjoin%2Fabc")).toBe(
      "intent://band.example:8080/join/abc#Intent;scheme=http;package=com.troubastack.app;" +
        "S.browser_fallback_url=http%3A%2F%2Fband.example%3A8080%2Flogin%3Fnext%3D%252Fjoin%252Fabc%26noapp%3D1;end",
    );
    expect(openInAppUrl("/login-email/x", "https://band.example/login-email/x")).toContain(";scheme=https;");
  });
});
