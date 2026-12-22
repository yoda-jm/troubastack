import { describe, expect, it } from "vitest";
import { safeNext } from "../src/safeNext";

// T213: ?next= and the path carried by a login email come from someone else. Whatever they hold, the browser must stay
// on this site.
describe("safeNext", () => {
  it("keeps an in-app path", () => {
    for (const p of ["/me", "/join/abc", "/bands/1/songs/2?file=3&x=%2F%2Fa"]) expect(safeNext(p)).toBe(p);
  });
  it("never leaves the site", () => {
    const bad = ["//evil.example", "/\\evil.example", "/\t/evil.example", "/\n/evil.example", "https://evil.example", "javascript:x", "me", "", null, undefined];
    for (const p of bad) expect(safeNext(p)).toBe("/bands");
    // Why the backslash and the tab are refused: to a browser they are "//".
    expect(new URL("/\\evil.example", "https://here.example").host).toBe("evil.example");
    expect(new URL("/\t/evil.example", "https://here.example").host).toBe("evil.example");
  });
});
