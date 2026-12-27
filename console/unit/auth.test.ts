// The trips to the identity, with a fake browser: storage, location, fetch.
import { test } from "node:test";
import assert from "node:assert/strict";

const store = new Map<string, string>();
const went: string[] = [];
let answers: Array<(r: Response) => void> = [];
let full = false;
let locked = false;
Object.assign(globalThis, {
  sessionStorage: {
    getItem: (k: string) => {
      if (locked) throw new Error("SecurityError");
      return store.get(k) ?? null;
    },
    setItem: (k: string, v: string) => {
      if (full) throw new Error("QuotaExceededError");
      store.set(k, v);
    },
    removeItem: (k: string) => void store.delete(k),
  },
  location: { pathname: "/apps", search: "", assign: (u: URL) => went.push(String(u)) },
  fetch: () => new Promise<Response>((r) => answers.push(r)),
});
const { signIn, signOut } = await import("../src/lib/api/auth.ts");
/** The module as another tab loads it, with nothing in its memory. */
const anew = (tab: string) => import(`../src/lib/api/auth.ts?${tab}`) as Promise<typeof import("../src/lib/api/auth.ts")>;

const login = () =>
  new Response(
    JSON.stringify({
      authorizationEndpoint: "https://auth.test/authorize", tokenEndpoint: "https://auth.test/token", endSessionEndpoint: "https://auth.test/end",
      clientId: "cell-console", redirectUri: "https://console.test/", scope: "openid",
    }),
  );
const tick = () => new Promise((r) => setTimeout(r, 0));
const answer = async (i: number, r: Response) => (answers[i]!(r), await tick(), await tick());
// The redirect waits on the PKCE digest, which takes longer than a few ticks
// on a busy machine.
const redirected = async (n: number) => {
  for (let i = 0; i < 100 && went.length < n; i++) await new Promise((r) => setTimeout(r, 10));
  assert.equal(went.length, n);
};

test("everyone waiting on a failed login hears of it, also across a sign-out", { timeout: 2000 }, async () => {
  const poll = signIn().catch((e: Error) => e);
  const save = signIn().catch((e: Error) => e);
  await answer(0, new Response("down", { status: 503 }));
  assert.match(String(await poll), /HTTP 503/);
  assert.match(String(await save), /HTTP 503/);
  const waiting = signIn().catch((e: Error) => e);
  const out = signOut().catch((e: Error) => e);
  await answer(2, new Response("down", { status: 502 }));
  await answer(1, login()); // the superseded login comes back after the sign-out failed
  assert.match(String(await out), /HTTP 502/);
  assert.match(String(await waiting), /HTTP 502/);
  assert.equal(went.length, 0);
  answers = [];
});

test("a sign-in superseded by a sign-out and a retry keeps neither its state nor its redirect", { timeout: 2000 }, async () => {
  void signIn(); // a poll found no token; the identity answers slowly
  void signIn(); // a second poll joins the first trip
  assert.equal(answers.length, 1);
  const out = signOut().catch((e: Error) => e);
  await answer(1, new Response("down", { status: 503 }));
  assert.match(String(await out), /HTTP 503/);
  void signIn(); // "Sign in again"
  await answer(2, login());
  await redirected(1);
  const state = new URL(went[0]!).searchParams.get("state");
  await answer(0, login()); // the first lookup comes back late
  await new Promise((r) => setTimeout(r, 100));
  assert.equal(went.length, 1);
  assert.equal(JSON.parse(store.get("cell.login")!).state, state);
});

test("a login that cannot keep its state can be tried again", { timeout: 2000 }, async () => {
  answers = [];
  went.length = 0;
  full = true;
  // A fresh page: the last test's login left it.
  const { signIn } = await anew("fresh");
  const first = signIn().catch((e: Error) => e);
  await answer(0, login());
  assert.match(String(await first), /QuotaExceeded/);
  full = false;
  void signIn();
  await answer(1, login());
  await redirected(1);
});

test("a sign-out the storage refuses is an error for the page, not a thrown click", { timeout: 2000 }, async () => {
  locked = true;
  const out = signOut();
  locked = false;
  assert.ok(out instanceof Promise);
  await assert.rejects(out, /SecurityError/);
});

test("an open page renews its token in place, once for everyone who asks", { timeout: 2000 }, async (t) => {
  const page = { search: "?code=c&state=s", pathname: "/", assign: (u: URL) => went.push(String(u)) };
  const asked: string[] = [];
  let html = '<script type="module" src="/assets/index-a.js"></script>';
  let token: () => Response = () => new Response(JSON.stringify({ access_token: "first", refresh_token: "r1", expires_in: 10 }));
  Object.assign(globalThis, {
    location: page,
    history: { replaceState: () => {} },
    document: { querySelector: () => ({ getAttribute: () => "/assets/index-a.js" }) },
    fetch: async (url: string, init?: { body: URLSearchParams }) => {
      if (url === "/") return new Response(html);
      if (url === "/v0/login") return login();
      asked.push(`${init!.body.get("grant_type")} ${init!.body.get("refresh_token") ?? ""}`);
      return token();
    },
  });
  went.length = 0;
  store.clear();
  store.set("cell.login", JSON.stringify({ verifier: "v", state: "s", back: "/team" }));
  const { finishSignIn, fresh, lasts, signOut } = await anew("renew");
  // A page loaded again has a token and nothing to renew it with.
  store.set("cell.tokens", JSON.stringify({ access: "short", idToken: "", expires: Date.now() + 200_000, obtained: 0 }));
  assert.equal(lasts(), false, "it signs in now, not in the middle of a form");
  assert.equal(await finishSignIn(), true);

  // The first token ends within its 30 seconds of slack: it is renewed.
  token = () => new Response(JSON.stringify({ access_token: "second", refresh_token: "r2", expires_in: 10 }));
  assert.deepEqual(await Promise.all([fresh(), fresh(), fresh()]), ["second", "second", "second"]);
  assert.deepEqual(asked, ["authorization_code ", "refresh_token r1"]);
  assert.ok(![...store.values()].some((v) => v.includes("r2")), "what renews the token is never stored");

  // The identity away says nothing about the session: asked again until it is
  // back, a refused connection like a 5xx (E-1056), and then an error to try again.
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const passes = async (p: Promise<unknown>) => {
    for (let done = false; !done; ) {
      void p.catch(() => {}).then(() => (done = true));
      await new Promise((r) => setImmediate(r));
      t.mock.timers.tick(5000);
    }
    return p;
  };
  const down = [() => new Response("down", { status: 503 }), (): Response => { throw new TypeError("Failed to fetch"); }];
  token = () => down.shift()?.() ?? new Response(JSON.stringify({ access_token: "third", refresh_token: "r2", expires_in: 10 }));
  assert.equal(await passes(fresh()), "third");
  token = () => new Response("down", { status: 503 });
  await assert.rejects(passes(fresh()), /You stay signed in.*HTTP 503/);
  t.mock.timers.reset();

  // A newer console on the cell: the login loads it, the renewal stays for later.
  html = '<script type="module" src="/assets/index-b.js"></script>';
  assert.equal(await fresh(), undefined);
  html = html.replace("-b", "-a");

  // Signed out while the identity answers: the answer is dropped.
  token = () => {
    void signOut();
    return new Response(JSON.stringify({ access_token: "late", refresh_token: "r3" }));
  };
  assert.equal(await fresh(), undefined);
  assert.equal(store.has("cell.tokens"), false);
  assert.equal(asked.at(-1), "refresh_token r2");
});

test("a session that ended needs a login", { timeout: 2000 }, async () => {
  store.set("cell.login", JSON.stringify({ verifier: "v", state: "s", back: "/" }));
  const { finishSignIn, fresh } = await anew("ended");
  let n = 0;
  const fetches = globalThis.fetch;
  globalThis.fetch = (async (url: string, init?: RequestInit) => {
    if (url === "/" || url === "/v0/login") return fetches(url, init);
    return n++ ? new Response('{"error":"invalid_grant"}', { status: 400 }) : new Response(JSON.stringify({ access_token: "a", refresh_token: "r", expires_in: 10 }));
  }) as typeof fetch;
  await finishSignIn();
  assert.equal(await fresh(), undefined);
  assert.equal(await fresh(), undefined);
  assert.equal(n, 2, "a refused renewal is not tried again");
});

test("a token that ends while a call waits for the sign-in is renewed, and the call goes on (E-1056)", { timeout: 2000 }, async () => {
  store.set("cell.login", JSON.stringify({ verifier: "v", state: "s", back: "/" }));
  const { finishSignIn, fresh } = await anew("waits");
  const { untilStarted } = await import("../src/lib/api/starts.ts");
  const gone = () => new Response(JSON.stringify({ error: "The sign-in does not answer right now", code: "sign-in-away" }), { status: 503, headers: { "Retry-After": "0.001" } });
  // Its own login; away and back for the one that asks; away once more for the renewal.
  const logins = [login, gone, login, gone, login];
  const tokens = ["first", "second"], calls: string[] = [];
  globalThis.fetch = (async (url: string) => {
    if (url === "/") return new Response('<script type="module" src="/assets/index-a.js"></script>');
    if (url === "/v0/login") return logins.shift()!();
    return new Response(JSON.stringify({ access_token: tokens.shift(), refresh_token: "r", expires_in: 10 }));
  }) as typeof fetch;
  await finishSignIn();
  const a = await untilStarted(
    new Request("https://console.test/v0/apps"),
    async (r) => (calls.push(r.headers.get("Authorization") ?? ""), calls.length === 1 ? gone() : new Response("{}")),
    async (r) => r.headers.set("Authorization", `Bearer ${await fresh()}`),
  );
  assert.deepEqual([a.status, calls, logins.length], [200, ["", "Bearer second"], 0]);
});

test("a page that says where to sign in leaves at once, and is asked back in once (E-1465)", { timeout: 2000 }, async () => {
  const where = { ...((await login().json()) as object), company: "Bakery" };
  const page = { search: "", pathname: "/apps", hash: "", assign: (u: URL) => went.push(String(u)) };
  const asked: string[] = [];
  Object.assign(globalThis, {
    location: page,
    history: { replaceState: () => {} },
    document: { getElementById: (id: string) => (id === "cell-login" ? { textContent: JSON.stringify(where) } : null) },
    fetch: async (url: string) => (asked.push(url), new Response(JSON.stringify({ access_token: "a", refresh_token: "r", expires_in: 300 }))),
  });
  went.length = 0;
  store.clear();
  const out = await anew("told");
  assert.equal(out.leaves(), true);
  void out.signIn();
  await redirected(1);
  assert.deepEqual(asked, [], "nothing is asked on the way out");
  // Back with a code there is something to do here; the code is redeemed once, whoever waits for it.
  page.search = `?code=c&state=${(JSON.parse(store.get("cell.login")!) as { state: string }).state}`;
  const back = await anew("told-back");
  assert.equal(back.leaves(), false);
  assert.deepEqual(await Promise.all([back.finishSignIn(), back.finishSignIn()]), [true, true]);
  assert.deepEqual(asked, ["https://auth.test/token"]);
  // Pages that greet somebody new are shown first.
  for (const [pathname, search] of [["/welcome", ""], ["/invite", ""], ["/me", "?change=password"], ["/", "?error=access_denied"]]) {
    store.clear();
    Object.assign(page, { pathname, search });
    assert.equal((await anew(`told-${pathname}`)).leaves(), false, pathname);
  }
  // A link that waits for somebody else to be signed out opens first, and only then the sign-in.
  Object.assign(page, { pathname: "/", search: "" });
  store.set("cell.link", "/invite#tok");
  const waits = await anew("told-link");
  assert.deepEqual([waits.leaves(), waits.linkAgain(), waits.leaves()], [false, "/invite#tok", true]);
});
