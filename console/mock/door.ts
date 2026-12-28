// The made-up cell's sign-in, for the console that has one of its own
// (console-next): a page to sign in with one press, one for a new password, and
// one after signing out. On a cell these are the identity's pages
// (deploy/base/identity-theme); nothing is typed here.
import type { IncomingMessage } from "node:http";

type Said = { status: number; headers: Record<string, string>; page?: string; /** An answer of the API, in its shape. */ json?: object };
const PLAIN = { status: 200, headers: {} };
const IN = "mock-session";
/** Who came back from the sign-in last: the token is theirs. */
let last: string | undefined;

const page = (german: boolean, title: string, text: string, acts: [label: string, href: string][]): Said => ({
  status: 200,
  headers: { "Content-Type": "text/html; charset=utf-8" },
  page: `<!doctype html><html lang="${german ? "de" : "en"}"><meta name="viewport" content="width=device-width"><meta name="color-scheme" content="light dark"><title>${title}</title>
<style>body{font:15px/1.5 system-ui;min-height:100svh;margin:0;display:grid;place-content:center;justify-items:center;gap:8px;text-align:center;padding:16px;box-sizing:border-box}h1{font-size:24px;margin:0}p{margin:0 0 16px;max-width:26rem;opacity:.7}a{display:block;padding:8px 16px;border-radius:8px;color:inherit;text-decoration:none}a:first-of-type{background:CanvasText;color:Canvas}</style>
<h1>${title}</h1><p>${text}</p>${acts.map(([label, href]) => `<a href="${href.replace(/&/g, "&amp;").replace(/"/g, "&quot;")}">${label}</a>`).join("")}`,
});

/**
 * What the sign-in answers; nothing for any other address. done says where it
 * sends who changed something, me is who this cell is looked at as.
 */
export function atTheDoor(req: IncomingMessage, done: () => string, me: string, idToken: (who: string) => string): Said | undefined {
  const url = new URL(req.url!, `http://${req.headers.host}`), q = url.searchParams, cookies = req.headers.cookie ?? "";
  const german = (q.get("ui_locales") ?? /cell_lang=(\w+)/.exec(cookies)?.[1]) !== "en", say = (de: string, en: string) => (german ? de : en);
  const made = say("Hier steht auf einer echten Plattform ihre eigene Seite. Diese ist erfunden, du musst nichts eingeben.", "On a real platform its own page stands here. This one is made up, there is nothing to type.");
  const here = (more: string) => `${url.pathname}${url.search}&${more}`;
  const back = (more = "") => `/?code=mock&state=${encodeURIComponent(q.get("state") ?? "")}${more}`;
  const inside = new RegExp(`${IN}=([^;]+)`).exec(cookies)?.[1]?.replace(/^1$/, me);
  const go = (to: string, cookie?: string): Said => ({ status: 302, headers: { Location: to, ...(cookie && { "Set-Cookie": cookie }) } });
  if (url.pathname === "/v0/login") {
    // While it restarts (the cookie mock-signin=away) it does not say.
    if (/(?:^|; )mock-signin=away/.test(cookies)) return undefined;
    return { ...PLAIN, json: { issuer: "", authorizationEndpoint: `${url.origin}/v0/identity`, tokenEndpoint: "/v0/identity/token", endSessionEndpoint: `${url.origin}/v0/identity/end`, clientId: "cell-console", redirectUri: `${url.origin}/`, scope: "openid" } };
  }
  if (url.pathname === "/v0/identity/token") return { ...PLAIN, json: { access_token: "mock", id_token: idToken(last ?? me), refresh_token: "mock", expires_in: 1e9 } };
  if (url.pathname === "/v0/identity/end") {
    const out = page(german, say("Du bist abgemeldet", "You are signed out"), made, [[say("Wieder anmelden", "Sign in again"), "/"]]);
    return { ...out, headers: { ...out.headers, "Set-Cookie": `${IN}=; Path=/; Max-Age=0` } };
  }
  if (url.pathname !== "/v0/identity") return undefined;
  if (q.get("kc_action")) {
    if (q.has("yes")) return go(done());
    return page(german, q.get("kc_action") === "UPDATE_PASSWORD" ? say("Neues Passwort", "New password") : say("Handy verbinden", "Connect a phone"), made, [[say("Speichern", "Save"), here("yes=1")], [say("Abbrechen", "Cancel"), back("&kc_action_status=cancelled")]]);
  }
  const who = q.get("login_hint") ?? me;
  if (q.has("yes")) return (last = who), go(back(), q.has("max_age") ? "mock-who=; Path=/; Max-Age=0" : `${IN}=${who}; Path=/`);
  // Whoever is signed in in this browser stays it, also when a link was for somebody else.
  if (inside && !q.has("max_age")) return (last = inside), go(back());
  // Somebody new brings a password that works once. As on a cell it is taken only from the console's own address, told as that and no more.
  if (q.has("login_hint") && req.headers.referer === `${url.origin}/`) return page(german, say("Wähle dein Passwort", "Choose your password"), made, [[say("Speichern", "Save"), here("yes=1")]]);
  return page(german, say("Anmelden", "Sign in"), made, [[say("Anmelden", "Sign in"), here("yes=1")], [say("Abbrechen", "Cancel"), `/?error=access_denied&state=${encodeURIComponent(q.get("state") ?? "")}`]]);
}
