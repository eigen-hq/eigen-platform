// A sign-in that ended elsewhere (E-1146): the next one follows by itself, without a dead end and without going in circles.
import { test } from "node:test";
import assert from "node:assert/strict";

test("a refused sign-in leads to a new one, whoever's it was and however new it is", async () => {
  // Anna's, from a moment ago; she signed out on another page, and Carla came in the same tab.
  const store = new Map<string, string>([["cell.tokens", JSON.stringify({ access: "annas", idToken: "", expires: Date.now() + 300_000 })]]), gone: string[] = [];
  let good = "carlas";
  Object.assign(globalThis, {
    sessionStorage: { getItem: (k: string) => store.get(k) ?? null, setItem: (k: string, v: string) => void store.set(k, v), removeItem: (k: string) => void store.delete(k) },
    location: { origin: "https://console.test", pathname: "/", search: "", hash: "", assign: (to: URL) => void gone.push(String(to)) },
    history: { replaceState: () => {} },
    document: { activeElement: null, documentElement: { lang: "en" }, querySelector: () => null },
    fetch: async (x: string | Request) => {
      const url = typeof x === "string" ? x : x.url;
      if (url.endsWith("/v0/login")) return Response.json({ authorizationEndpoint: "https://auth.test/authorize", tokenEndpoint: "https://auth.test/token", clientId: "cell-console", redirectUri: "https://console.test/", scope: "openid" });
      if (url === "https://auth.test/token") return Response.json({ access_token: "carlas", expires_in: 300 });
      return (x as Request).headers.get("Authorization") === `Bearer ${good}` ? Response.json({ username: "carla" }) : Response.json({ error: "Your sign-in ran out", code: "signed-out" }, { status: 401 });
    },
  });
  const auth = await import("../src/lib/api/auth.ts"), { api } = await import("../src/lib/api/client.ts");
  const left = async (n: number) => {
    for (let i = 0; i < 100 && gone.length < n; i++) await new Promise((r) => setTimeout(r, 10));
    assert.equal(gone.length, n);
  };
  void api.GET("/v0/whoami");
  await left(1);
  Object.assign(location, { search: `?code=c&state=${(JSON.parse(store.get("cell.login")!) as { state: string }).state}` });
  await auth.finishSignIn();
  // A new one the platform never took says so.
  good = "nobodys";
  await assert.rejects(api.GET("/v0/whoami"), auth.LoginError);
  // Taken until now: she signed out in another tab.
  good = "carlas";
  assert.equal((await api.GET("/v0/whoami")).response.status, 200);
  assert.equal(auth.circles(), false);
  assert.equal(((await import(`../src/lib/api/auth.ts${"?next"}`)) as typeof auth).circles(), true, "the page that opens next goes in no circles");
});
