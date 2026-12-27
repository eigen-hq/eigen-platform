// Unit checks of who may open which page (shell/nav.ts), run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { AREAS, opens, visible, type Role } from "../src/shell/nav.ts";

const ROLES: Role[] = ["admin", "auditor", "manager", "viewer", "none"];
const all = ["admin", "auditor", "manager", "viewer"], oversee = ["admin", "auditor"], admin = ["admin"], everyone = [...all, "none"];
// The router, the side bar and every link in a message or an answer go by this.
const MAY: Record<string, string[]> = {
  "/": all, "/changes": all, "/knowledge": all, "/map": admin,
  "/apps": all, "/apps/nextcloud": all, "/catalog": admin, "/deploys": admin, "/jobs": admin,
  "/team": oversee, "/team/lea": oversee, "/access": oversee, "/devices": everyone,
  "/backups": all,
  "/security": oversee, "/updates": oversee, "/in-and-out": oversee, "/audit": oversee, "/privacy": oversee, "/malware": admin, "/evidence": admin,
  "/storage": all, "/machines": all, "/databases": admin,
  "/addresses": admin, "/mail": admin, "/ai": admin, "/agents": admin, "/move": admin,
  "/guide": everyone, "/assistant": everyone, "/own": everyone, "/me": everyone,
  "/nowhere": [],
};

test("a page opens for whom it is, wherever it is asked", () => {
  for (const [page, who] of Object.entries(MAY)) assert.deepEqual(ROLES.filter((r) => opens(page, r)), ROLES.filter((r) => who.includes(r)), page);
});

test("a tab is for nobody whom its area is not for, but for a page everyone has", () => {
  for (const a of AREAS)
    if (typeof a !== "string") for (const t of a.tabs) for (const r of ROLES) if (visible(t, r) && t.href !== "/devices") assert.ok(visible(a, r), `${t.href} for ${r}`);
});
