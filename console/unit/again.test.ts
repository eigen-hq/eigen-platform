// What does lasting harm wants a sign-in from a short while ago (E-1142): the
// small window it is made in, and the call that goes out once more after it.
import { test } from "node:test";
import assert from "node:assert/strict";

const store = new Map<string, string>();
let opened: URL | undefined, closed = 0;
const page = { origin: "https://console.test", pathname: "/team", search: "", hash: "", assign: (u: URL) => (opened = u) };
const idOf = (who: object) => `x.${Buffer.from(JSON.stringify(who)).toString("base64url")}.x`;
const signs = (sub: string, access: string) => new Response(JSON.stringify({ access_token: access, id_token: idOf({ sub, auth_time: Date.now() / 1000 }), refresh_token: "r", expires_in: 300 }));
let token: () => Response = () => signs("anna", "new");
let api: (r: Request) => Promise<Response>;
Object.assign(globalThis, {
  sessionStorage: { getItem: (k: string) => store.get(k) ?? null, setItem: (k: string, v: string) => store.set(k, v), removeItem: (k: string) => void store.delete(k) },
  location: page,
  document: { activeElement: null, documentElement: { lang: "en" } },
  history: { replaceState: () => {} },
  screenX: 0, screenY: 0, outerWidth: 1280, outerHeight: 800,
  window: { open: (u: URL) => ((opened = u), { focus: () => {}, closed: false }), close: () => closed++ },
  fetch: async (x: string | Request) => {
    if (x === "/v0/login") return new Response(JSON.stringify({ authorizationEndpoint: "https://auth.test/authorize", tokenEndpoint: "https://auth.test/token", clientId: "cell-console", redirectUri: "https://console.test/", scope: "openid" }));
    return x === "https://auth.test/token" ? token() : api(x as Request);
  },
});
const old = () => store.set("cell.tokens", JSON.stringify({ access: "old", idToken: idOf({ sub: "anna", auth_time: Date.now() / 1000 - 90_000 }), expires: Date.now() + 200_000 }));
const auth = await import("../src/lib/api/auth.ts");

/** The small window comes back from the identity with this. The page tries to finish a sign-in of its own first (boot.ts), which this is not. */
const comesBack = async (said: string) => {
  page.search = `?${said}&state=${opened!.searchParams.get("state")}`;
  assert.equal(await auth.finishSignIn(), false);
  assert.equal(auth.handsOver(() => {}), true);
  page.search = "";
};

test("somebody signs in once more in a small window, and the page they are on has it", { timeout: 5000 }, async () => {
  old();
  const o = await auth.once(3600);
  assert.ok(o.open());
  assert.equal(opened!.searchParams.get("max_age"), "3300", "less than the platform allows, or the sign-in passes as it is");
  await comesBack("code=c");
  assert.equal(await o.done, true);
  assert.equal(await auth.fresh(), "new");
  assert.equal(auth.justAsked(), true);
  while (!closed) await new Promise((r) => setTimeout(r, 5));

  // Somebody else signed in there: this page is not theirs.
  old();
  token = () => signs("tom", "toms");
  const other = await auth.once(3600);
  other.open();
  await comesBack("code=c");
  assert.equal(await other.done, false);

  // It said no, and nothing has changed.
  old();
  const no = await auth.once(3600);
  no.open();
  await comesBack("error=access_denied");
  await assert.rejects(no.done, /access_denied/);
  assert.equal(await auth.fresh(), "old");
  // No page of the console's own is such a window.
  assert.equal(auth.handsOver(() => {}), false);
});

test("a refused step waits for the sign-in and goes out once more as it was", { timeout: 5000 }, async () => {
  const { api: client, isLeft, onWho } = await import("../src/lib/api/client.ts");
  old();
  const got: string[] = [];
  api = async (r) => {
    got.push(`${r.method} ${r.headers.get("Authorization")} ${r.headers.get("Accept-Language")} ${await r.text()}`);
    if (r.headers.get("Authorization") === "Bearer new") return new Response(null, { status: 204 });
    return new Response(JSON.stringify({ error: "Please confirm that it is you", code: "sign-in-again" }), { status: 401, headers: { "WWW-Authenticate": 'Bearer error="insufficient_user_authentication", max_age="3600"' } });
  };
  const asked: unknown[] = [];
  onWho(async (why, within) => {
    asked.push([why.error, within]);
    store.set("cell.tokens", JSON.stringify({ access: "new", idToken: "", expires: Date.now() + 200_000 }));
    return true;
  });
  const done = await client.DELETE("/v0/users/{name}", { params: { path: { name: "tom" } }, body: { successor: "mira" } as never });
  assert.equal(done.response.status, 204);
  assert.deepEqual(asked, [["Please confirm that it is you", 3600]]);
  assert.deepEqual(got, ['DELETE Bearer old en {"successor":"mira"}', 'DELETE Bearer new en {"successor":"mira"}']);

  // They leave it: it is not sent again, and nothing is called a failure.
  old();
  onWho(async () => false);
  await assert.rejects(client.DELETE("/v0/users/{name}", { params: { path: { name: "tom" } } }), isLeft);
  assert.equal(got.length, 3);

  // What a page only reads takes the whole page to the sign-in.
  opened = undefined;
  void client.GET("/v0/users");
  while (!opened) await new Promise((r) => setTimeout(r, 5));
  assert.equal((opened as URL).searchParams.get("max_age"), "3300");
  assert.equal(JSON.parse(store.get("cell.login")!).back, "/team");
});

// Somebody signed in here a moment ago and out again on another page: whoever comes next signs in, and reads of no
// account the platform does not know (E-1146).
test("a refused sign-in found in the tab, however new, leads to a new one", async () => {
  const fresh = Date.now();
  store.set("cell.tokens", JSON.stringify({ access: "annas", idToken: "", expires: fresh + 300_000, obtained: fresh }));
  api = async () => new Response(JSON.stringify({ error: "Your sign-in ran out", code: "signed-out" }), { status: 401 });
  const { justSignedIn } = (await import(`../src/lib/api/auth.ts?${"found"}`)) as typeof import("../src/lib/api/auth.ts");
  assert.equal(justSignedIn(), false);
});
