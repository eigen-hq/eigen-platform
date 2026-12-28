// The way to the sign-in and back, with a made-up browser: storage, address, fetch.
import assert from "node:assert/strict";
import { beforeEach, test } from "node:test";

type Auth = typeof import("../src/lib/api/auth.ts");
type Call = typeof import("../src/lib/api/call.ts");
const store = new Map<string, string>(), went: URL[] = [];
const page = { pathname: "/", search: "", hash: "", origin: "https://console.test", assign: (u: URL) => went.push(u) };
const go = (to: string) => {
  const u = new URL(to, page.origin);
  Object.assign(page, { pathname: u.pathname, search: u.search, hash: u.hash });
};
let answers: (r: Request) => Response | Promise<Response>;
Object.assign(globalThis, {
  sessionStorage: { getItem: (k: string) => store.get(k) ?? null, setItem: (k: string, v: string) => store.set(k, v), removeItem: (k: string) => store.delete(k) },
  location: page,
  history: { replaceState: (_: unknown, __: string, to: string) => go(to) },
  document: { querySelector: () => null },
  fetch: async (to: string | Request, init?: RequestInit) => answers(to instanceof Request ? to : new Request(new URL(to, page.origin), init)),
});
const json = (body: object, status = 200, headers = {}) => new Response(JSON.stringify(body), { status, headers });
const where = { authorizationEndpoint: "https://auth.test/authorize", tokenEndpoint: "https://auth.test/token", endSessionEndpoint: "https://auth.test/end", clientId: "cell-console", redirectUri: "https://console.test/", scope: "openid" };
const claims = (c: object) => `x.${Buffer.from(JSON.stringify(c)).toString("base64url")}.x`;
/** A page loaded anew has nothing in its memory. */
let n = 0;
const auth = () => import(`../src/lib/api/auth.ts?${n++}`) as Promise<Auth>;
/** call.ts holds on to one of them. */
const { call, onEnded, onWho } = (await import("../src/lib/api/call.ts")) as Call;
const token = (more = {}) => store.set("cell.tokens", JSON.stringify({ access: "t", idToken: claims({ sub: "anna" }), expires: Date.now() + 7200_000, obtained: 0, ...more }));
const left = async (many = 1) => {
  for (let i = 0; i < 100 && went.length < many; i++) await new Promise((r) => setTimeout(r, 10));
  assert.equal(went.length, many);
  return went.at(-1)!;
};
const never = (p: Promise<unknown>) => Promise.race([p.then(() => "answered", () => "failed"), new Promise((r) => setTimeout(r, 50, "waits"))]);

beforeEach(() => {
  store.clear();
  went.length = 0;
  go("/");
  answers = (r) => (r.url.endsWith("/v0/login") ? json(where) : json({ access_token: "t", id_token: claims({ sub: "anna" }), refresh_token: "r", expires_in: 300 }));
});

test("who is not signed in goes to the sign-in, and back to the page they wanted", { timeout: 5000 }, async () => {
  go("/machines?open=m1");
  void (await auth()).arrive();
  const to = (await left()).searchParams, kept = JSON.parse(store.get("cell.login")!) as { verifier: string; state: string };
  assert.equal(to.get("redirect_uri"), where.redirectUri);
  assert.equal(to.get("code_challenge"), Buffer.from(await crypto.subtle.digest("SHA-256", new TextEncoder().encode(kept.verifier))).toString("base64url"));
  const sent: URLSearchParams[] = [], usual = answers;
  answers = async (r) => (r.method === "POST" && sent.push(new URLSearchParams(await r.clone().text())), usual(r));
  go(`/?code=c&state=${to.get("state")}`);
  const back = (await auth()).arrive();
  assert.equal(page.pathname + page.search, "/machines?open=m1", "before anything else reads the address");
  await back;
  assert.equal(sent[0]!.get("code_verifier"), kept.verifier);
  assert.ok(store.has("cell.tokens") && !store.has("cell.login"));
  assert.ok(![...store.values()].some((v) => v.includes('"r"')), "what renews the token is never stored");
});
test("an answer nobody here asked for signs nobody in", async () => {
  store.set("cell.login", JSON.stringify({ verifier: "v", state: "mine", back: "/" }));
  go("/?code=c&state=theirs");
  await assert.rejects((await auth()).arrive(), /too old/);
  go("/?error=access_denied&state=mine");
  await assert.rejects((await auth()).arrive(), /did not work/);
  assert.ok(!store.has("cell.tokens"));
});
test("a new password comes back to where one asked for it, and a link's to the profile", { timeout: 5000 }, async () => {
  token();
  go("/apps?settings=you");
  void (await auth()).change("password");
  assert.equal((await left()).searchParams.get("kc_action"), "UPDATE_PASSWORD");
  assert.equal(JSON.parse(store.get("cell.login")!).back, "/apps?settings=you");
  go("/me?change=password");
  void (await auth()).arrive();
  await left(2);
  assert.equal(JSON.parse(store.get("cell.login")!).back, "/?settings=you");
});
test("signing out drops the token at once, and wins over a sign-in on its way", { timeout: 5000 }, async () => {
  token();
  const a = await auth();
  void a.signIn();
  void a.signOut();
  assert.ok(!store.has("cell.tokens"));
  assert.equal((await left()).pathname, "/end");
  assert.ok(went[0]!.searchParams.get("id_token_hint"));
  await new Promise((r) => setTimeout(r, 50));
  assert.equal(went.length, 1);
});
test("a sign-out nobody hears is told, and can be done again", { timeout: 5000 }, async () => {
  token();
  answers = () => Promise.reject(new TypeError("Failed to fetch"));
  const a = await auth();
  await assert.rejects(a.signOut(), /does not answer/);
  assert.ok(!store.has("cell.tokens"));
  answers = () => json(where);
  void a.signOut();
  assert.equal((await left()).pathname, "/end");
});
test("every call says who makes it", async () => {
  token();
  let r!: Request;
  answers = (x) => ((r = x), json([]));
  await call("/v0/apps", { method: "PUT", headers: { "Content-Type": "application/json" }, body: "{}" });
  assert.deepEqual([r.headers.get("Authorization"), r.headers.get("Content-Type"), r.headers.get("Accept-Language"), await r.text()], ["Bearer t", "application/json", "de", "{}"]);
});
test("a refused new token is told instead of asked for again and again", { timeout: 5000 }, async () => {
  token({ obtained: Date.now() });
  answers = () => json({ error: "no" }, 401);
  await assert.rejects(call("/v0/apps"), /does not accept/);
  assert.equal(went.length, 0);
});
test("a closed account ends the page in the platform's words", { timeout: 5000 }, async () => {
  token();
  const heard: string[] = [];
  onEnded((why) => heard.push(why.error));
  answers = () => json({ error: "Your account is closed", code: "account-closed" }, 401);
  assert.equal(await never(call("/v0/apps")), "waits");
  assert.deepEqual(heard, ["Your account is closed"]);
  assert.equal(went.length, 0);
});
test("what does lasting harm waits for one more sign-in and then goes out as it was", { timeout: 5000 }, async () => {
  token();
  const bodies: string[] = [], old = () => json({ error: "Is it you", code: "sign-in-again" }, 401, { "WWW-Authenticate": 'Bearer max_age="3600"' });
  answers = async (r) => (bodies.push(`${r.headers.get("Authorization")} ${await r.text()}`), bodies.length % 2 ? old() : json({}));
  onWho(async (_, within) => (assert.equal(within, 3600), token({ access: "new" }), true));
  assert.equal((await call("/v0/x", { method: "POST", body: "b" })).status, 200);
  assert.deepEqual(bodies, ["Bearer t b", "Bearer new b"]);
  onWho(async () => false);
  await assert.rejects(call("/v0/x", { method: "POST", body: "b" }), /Nothing has changed/);
  assert.equal(bodies.length, 3);
});
