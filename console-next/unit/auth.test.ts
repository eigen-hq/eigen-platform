// The way to the sign-in and back, with a made-up browser: storage, address, fetch.
import assert from "node:assert/strict";
import { beforeEach, test } from "node:test";
import { untilStarted } from "../src/lib/api/starts.ts";

type Auth = typeof import("../src/lib/api/auth.ts");
type Call = typeof import("../src/lib/api/call.ts");
const store = new Map<string, string>(), went: URL[] = [], told: string[] = [];
const page = { pathname: "/", search: "", hash: "", origin: "https://console.test", assign: (u: URL) => went.push(u), replace: (u: string) => went.push(Object.assign(new URL(u, "https://console.test"), { toString: () => u })) };
const go = (to: string) => {
  const u = new URL(to, page.origin);
  Object.assign(page, { pathname: u.pathname, search: u.search, hash: u.hash });
};
let answers: (r: Request) => Response | Promise<Response>;
Object.assign(globalThis, {
  sessionStorage: { getItem: (k: string) => store.get(k) ?? null, setItem: (k: string, v: string) => store.set(k, v), removeItem: (k: string) => store.delete(k) },
  location: page,
  history: { replaceState: (_: unknown, __: string, to: string) => go(to) },
  document: { querySelector: () => null, createElement: () => ({ click(this: { href: string; referrerPolicy: string }) { went.push(new URL(this.href)); told.push(this.referrerPolicy); } }) },
  fetch: async (to: string | Request, init?: RequestInit) => answers(to instanceof Request ? to : new Request(new URL(to, page.origin), init)),
});
const json = (body: object, status = 200, headers = {}) => new Response(JSON.stringify(body), { status, headers });
const where = { authorizationEndpoint: "https://auth.test/authorize", tokenEndpoint: "https://auth.test/token", endSessionEndpoint: "https://auth.test/end", clientId: "cell-console", redirectUri: "https://console.test/", scope: "openid" };
const claims = (c: object) => `x.${Buffer.from(JSON.stringify(c)).toString("base64url")}.x`;
/** A page loaded anew has nothing in its memory. */
let n = 0;
const auth = () => import(`../src/lib/api/auth.ts?${n++}`) as Promise<Auth>;
/** call.ts holds on to one of them. */
const { byLink, call, onEnded, onWho } = (await import("../src/lib/api/call.ts")) as Call;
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

test("whoami goes out in the browser's own languages", async () => {
  token();
  let r!: Request;
  answers = (x) => ((r = x), json({}));
  await call("/v0/whoami");
  assert.equal(r.headers.has("Accept-Language"), false);
});
test("something else than the platform answers for the sign-in: that is told as away", async () => {
  answers = () => new Response("<!doctype html>");
  await assert.rejects((await auth()).signIn(), (e: { failure: { code: string } }) => e.failure.code === "unavailable");
});

/** A page that just signed in, with a token that ends within its 30 seconds of slack. */
const signedIn = async () => {
  store.set("cell.login", JSON.stringify({ verifier: "v", state: "s", back: "/" }));
  go("/?code=c&state=s");
  const a = await auth();
  await a.arrive();
  return a;
};
/** What the identity says to each request for a token; console is what the cell serves as its page. */
const identity = (says: (body: URLSearchParams) => Response | Promise<Response>, console = () => "/assets/a.js") =>
  (answers = async (r) => (r.method === "POST" ? says(new URLSearchParams(await r.text())) : r.url.endsWith("/v0/login") ? json(where) : new Response(console())));
const short = (access: string, more = {}) => json({ access_token: access, refresh_token: `${access}-renews`, expires_in: 10, ...more });

test("an open page renews its token in place, once for everyone who asks", { timeout: 5000 }, async (t) => {
  let served = "/assets/a.js", next = (): Response | Promise<Response> => short("first", { id_token: "a.b.c" });
  const asked: string[] = [];
  identity((b) => (asked.push(`${b.get("grant_type")} ${b.get("refresh_token") ?? ""}`), next()), () => served);
  t.mock.method(document, "querySelector", () => ({ getAttribute: () => "/assets/a.js" }) as never);
  const a = await signedIn();
  next = () => short("second");
  assert.deepEqual(await Promise.all([a.fresh(), a.fresh(), a.fresh()]), ["second", "second", "second"]);
  assert.deepEqual(asked, ["authorization_code ", "refresh_token first-renews"]);
  assert.equal(JSON.parse(store.get("cell.tokens")!).idToken, "a.b.c", "signing out still says whose session ends");
  assert.ok(![...store.values()].some((v) => v.includes("renews")), "what renews the token is never stored");

  // The identity away says nothing about the session (E-1056): asked again, and then an error to try again.
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const passes = async (p: Promise<unknown>) => {
    let done = false;
    void p.catch(() => {}).then(() => (done = true));
    while (!done) {
      await new Promise((r) => setImmediate(r));
      t.mock.timers.tick(5000);
    }
    return p;
  };
  const down = [() => json({}, 503), () => Promise.reject(new TypeError("Failed to fetch"))];
  next = () => down.shift()?.() ?? short("third");
  assert.equal(await passes(a.fresh()), "third");
  next = () => json({}, 503);
  await assert.rejects(passes(a.fresh()), /does not answer right now/);
  t.mock.timers.reset();

  // A newer console on the cell: the sign-in loads it, and the renewal stays for later.
  served = "/assets/b.js";
  const before = asked.length;
  assert.equal(await a.fresh(), undefined);
  assert.equal(asked.length, before);
  served = "/assets/a.js";

  // Signed out while the identity answers: the answer is dropped.
  next = () => (void a.signOut(), short("late"));
  assert.equal(await a.fresh(), undefined);
  assert.equal(store.has("cell.tokens"), false);
});
test("a session that ended needs a sign-in, and is not asked for twice", { timeout: 5000 }, async () => {
  let n = 0;
  identity(() => (n++ ? json({ error: "invalid_grant" }, 400) : short("first")));
  const a = await signedIn();
  assert.deepEqual([await a.fresh(), await a.fresh(), n], [undefined, undefined, 2]);
});
test("a token that ends while a call waits for the sign-in is renewed, and the call goes on (E-1056)", { timeout: 5000 }, async () => {
  let n = 0;
  identity(() => short(["first", "second"][n++]!));
  const a = await signedIn(), calls: string[] = [];
  const r = await untilStarted(
    new Request("https://console.test/v0/apps"),
    async (x) => (calls.push(x.headers.get("Authorization") ?? ""), calls.length === 1 ? json({ code: "sign-in-away" }, 503, { "Retry-After": "0.001" }) : json({})),
    async (x) => x.headers.set("Authorization", `Bearer ${await a.fresh()}`),
  );
  assert.deepEqual([r.status, calls], [200, ["", "Bearer second"]]);
});

test("a link hands somebody new to the sign-in, with a password no storage and no server sees", { timeout: 5000 }, async () => {
  go("/invite#secret");
  void (await auth()).comeIn({ username: "lea", password: "Once1" });
  const to = await left();
  assert.deepEqual([to.searchParams.get("login_hint"), to.hash, told.at(-1)], ["lea", "#first=Once1", "origin"]);
  assert.ok(![...store.values()].some((v) => v.includes("Once1")) && !to.search.includes("Once1"));
  answers = (r) => (r.method === "POST" ? json({ access_token: "t", id_token: claims({ preferred_username: "Lea" }) }) : json(where));
  go(`/?code=c&state=${to.searchParams.get("state")}`);
  await (await auth()).arrive();
  assert.equal(page.pathname + page.hash, "/", "the link is used up");
});
test("a link for somebody else than is signed in here waits until they signed out", { timeout: 5000 }, async () => {
  go("/invite#secret");
  void (await auth()).comeIn({ username: "lea", password: "Once1" });
  const state = (await left()).searchParams.get("state");
  answers = (r) => (r.method === "POST" ? json({ access_token: "t", id_token: claims({ preferred_username: "anna" }) }) : json(where));
  go(`/?code=c&state=${state}`);
  const a = await auth();
  await assert.rejects(a.arrive(), (e: { failure: { code: string } }) => e.failure.code === a.SOMEBODY_ELSE);
  void a.signOut();
  await left(2);
  go("/");
  void (await auth()).arrive();
  await left(3);
  assert.equal(String(went[2]), "/invite#secret");
  void (await auth()).arrive();
  assert.equal((await left(4)).pathname, "/authorize", "only once");
});
test("who turned back on the way in still has their link", { timeout: 5000 }, async () => {
  go("/invite#secret");
  void (await auth()).comeIn({ username: "lea", password: "Once1" });
  go(`/?error=access_denied&state=${(await left()).searchParams.get("state")}`);
  await assert.rejects((await auth()).arrive(), /did not work/);
  assert.equal(page.pathname + page.hash, "/invite#secret");
});
test("a link asks in its own name, never in that of who is signed in, and says what the platform says", async () => {
  token();
  const by: (string | null)[] = [];
  answers = (r) => (by.push(r.headers.get("Authorization")), json({ username: "lea" }));
  assert.deepEqual(await byLink("POST", "/v0/invitation", "secret"), { username: "lea" });
  assert.deepEqual(by, ["Bearer secret"]);
  answers = () => json({ error: "This link does not work any more", code: "link-over" }, 404);
  await assert.rejects(byLink("GET", "/v0/invitation", "secret"), (e: { failure: { code: string } }) => e.failure.code === "link-over");
  answers = () => Promise.reject(new TypeError("Failed to fetch"));
  await assert.rejects(byLink("GET", "/v0/invitation", "secret"), /does not answer/);
  assert.equal(went.length, 0);
});
