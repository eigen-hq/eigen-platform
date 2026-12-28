// The sign-in, as the current console does it (console/src/lib/api/auth.ts):
// OpenID Connect's authorization code with PKCE at the cell's identity, and GET
// /v0/login says where. A password is typed there and never here. The token
// lives in sessionStorage, so it ends with the tab. While a page is open its
// token is renewed in place (E-588); a page that cannot renew it signs in anew,
// which the identity answers without asking while its own session lasts.
import { LANG } from "../lang.ts";
import type { Failure } from "./read.svelte";
import type { components } from "./schema";
import { signInAnswers } from "./starts.ts";

type Login = components["schemas"]["Login"];
type Tokens = { access: string; idToken: string; expires: number; obtained: number };
type Pending = {
  verifier: string;
  state: string;
  back: string;
  /** They signed in once more for a step that wants it (E-1142). */
  again?: true;
  /** Whose account the link they came with is for, and that link (E-681, E-1132). */
  who?: string;
  link?: string;
};
/** Somebody new, with the password that works once. */
export type Newcomer = { username: string; password: string };
/** What a person changes about their own sign-in, at the identity (E-933). */
export type Change = "password" | "phone";
const ACTION: Record<Change, string> = { password: "UPDATE_PASSWORD", phone: "CONFIGURE_TOTP" };

const TOKENS = "cell.tokens";
const PENDING = "cell.login";
/** The link somebody came with while another person was signed in here: it opens again once that one is out. */
const LINK = "cell.link";
/** Where one's own sign-in stands in this console. */
const YOU = "/?settings=you";

const b64url = (data: Uint8Array) =>
  btoa(String.fromCharCode(...data))
    .replace(/\+/g, "-")
    .replace(/\//g, "_")
    .replace(/=+$/, "");
const random = (bytes: number) => b64url(crypto.getRandomValues(new Uint8Array(bytes)));

function load<T>(key: string): T | undefined {
  const raw = sessionStorage.getItem(key);
  return raw ? (JSON.parse(raw) as T) : undefined;
}

/** Why somebody is not signed in, for them to read. */
export class LoginError extends Error {
  readonly failure: Failure;
  constructor(failure: Failure) {
    super(failure.error);
    this.failure = failure;
  }
}
const later = { next: [{ text: "Try again in a minute." }] };

// The browser is on its way to the identity while a trip is set. Requests that
// find no token meanwhile join it instead of starting a second one: that would
// overwrite what the identity's answer must match, or turn a sign-out back into a
// sign-in. A sign-out always starts its own trip. Only the latest trip leaves;
// everyone who waits on an older one gets the latest one's outcome.
let trip = 0;
let current: Promise<never> | null = null;
let latest: Promise<never> = Promise.resolve() as Promise<never>;

function depart(where: () => Promise<{ url: URL; keep?: () => void; /** The identity hears which console they come from. */ named?: boolean }>, force = false): Promise<never> {
  if (current && !force) return current;
  const mine = ++trip;
  const run = (async (): Promise<never> => {
    try {
      const to = await where();
      if (mine !== trip) return latest;
      to.keep?.();
      // The identity takes a newcomer's password only from this console's address,
      // which the pages here otherwise never tell (Referrer-Policy).
      if (to.named) Object.assign(document.createElement("a"), { href: to.url.href, referrerPolicy: "origin" }).click();
      else location.assign(to.url);
    } catch (e) {
      if (mine !== trip) return latest;
      current = null;
      throw e;
    }
    return new Promise<never>(() => {});
  })();
  current = latest = run;
  return run;
}

/** Where to sign in, as the API wrote it into the page (E-1465): good for the moments in which the page opens. */
function told(): Login | undefined {
  const at = performance.now() < 10_000 ? globalThis.document?.getElementById?.("cell-login") : null;
  return at ? (JSON.parse(at.textContent) as Login) : undefined;
}

/** Where to sign in. It waits while the identity is away (E-1056): nobody is sent to an address that does not answer. */
async function login(waits = true): Promise<Login> {
  const known = told();
  if (known) return known;
  const r = await (waits ? signInAnswers() : fetch("/v0/login")).catch((e: unknown) => {
    throw new LoginError({ code: "unavailable", error: "The platform does not answer", detail: "Either your internet is down, or the platform itself is. Nothing you did caused it.", next: [{ text: "Open another website: if that does not work either, it is your internet." }], raw: String(e) });
  });
  // What is no answer of the platform's comes from something before it, such as a proxy.
  const said = r.ok ? ((await r.json().catch(() => undefined)) as Login | undefined) : undefined;
  if (!said) throw new LoginError({ code: "unavailable", error: "The sign-in does not answer", detail: "The platform may be starting.", ...later, raw: `HTTP ${r.status} from /v0/login` });
  return said;
}

/** The token, or undefined when a sign-in is needed. */
function token(): string | undefined {
  const t = load<Tokens>(TOKENS);
  return t && t.expires > Date.now() + 30_000 ? t.access : undefined;
}

/** What the sign-in says about the person; nothing where it does not. */
function claims(): { sub?: string; auth_time?: number; preferred_username?: string } {
  try {
    const part = load<Tokens>(TOKENS)!.idToken.split(".")[1]!.replace(/-/g, "+").replace(/_/g, "/");
    return JSON.parse(new TextDecoder().decode(Uint8Array.from(atob(part), (c) => c.charCodeAt(0))));
  } catch {
    return {};
  }
}

// What renews the token. Only in this page's memory, never in the storage: it
// outlives the token, and a page loaded again gets its own with its next sign-in.
let renewal: string | undefined;
/**
 * Whether this page keeps its sign-in while somebody works on it. A page that was
 * loaded again has only its short token left: it asks the identity right away, not
 * minutes later in the middle of a half-filled form.
 */
function lasts(): boolean {
  const t = load<Tokens>(TOKENS);
  return !!token() && (!!renewal || t!.expires > Date.now() + 3600_000);
}
let renewing: Promise<string | undefined> | null = null;

/** The token, renewed when it is about to end; undefined when a sign-in is needed. */
export async function fresh(): Promise<string | undefined> {
  const t = token();
  if (t || !renewal) return t;
  return (renewing ??= renew(renewal).finally(() => (renewing = null)));
}

/** How often a renewal is tried, five seconds apart: login() waits as long as the platform itself finds the identity away. */
const TRIES = 5;
async function renew(mine: string): Promise<string | undefined> {
  for (let tries = 1; ; tries++) {
    // A newer console runs on the cell: the sign-in loads it.
    if (await replaced()) return undefined;
    const l = await login();
    // An identity that is away answers through the ingress, which no page may read: a failed fetch.
    const r = await fetch(l.tokenEndpoint, {
      method: "POST",
      body: new URLSearchParams({ grant_type: "refresh_token", refresh_token: mine, client_id: l.clientId }),
    }).catch(() => null);
    const body = (await r?.json().catch(() => ({}))) as Answer | undefined;
    if (renewal !== mine) return undefined; // signed out meanwhile
    if (r?.status === 400 || r?.status === 401) {
      renewal = undefined; // the session ended: the identity decides whether to ask
      return undefined;
    }
    if (r?.ok && body?.access_token) return keep(body, mine);
    // That says nothing about the session, which stays: again in a moment.
    if (tries === TRIES) throw new LoginError({ code: "sign-in-away", error: "The sign-in does not answer right now", detail: "You stay signed in, and nothing is lost.", ...later, raw: r ? `HTTP ${r.status}` : "no answer" });
    await new Promise((go) => setTimeout(go, 5000));
  }
}

/** Whether the cell serves another console than the one this page runs. */
async function replaced(): Promise<boolean> {
  const runs = document.querySelector('script[type="module"][src]')?.getAttribute("src");
  const r = await fetch("/").catch(() => null);
  return !!runs && !!r?.ok && !(await r.text()).includes(runs);
}

type Answer = { access_token?: string; id_token?: string; refresh_token?: string; expires_in?: number };

/** Keeps what the identity gave; with before, a renewal by that token, which is no new sign-in: once it is refused, a sign-in helps. */
function keep(a: Answer, before?: string): string {
  const was = before ? load<Tokens>(TOKENS) : undefined;
  const tokens: Tokens = { access: a.access_token!, idToken: a.id_token ?? was?.idToken ?? "", expires: Date.now() + (a.expires_in ?? 300) * 1000, obtained: before ? (was?.obtained ?? 0) : Date.now() };
  sessionStorage.setItem(TOKENS, JSON.stringify(tokens));
  renewal = a.refresh_token ?? before;
  return tokens.access;
}

/** Whether the token came from a sign-in in the last minute. If the API refuses such a token, another one would only bring the same answer. */
export function justSignedIn(): boolean {
  const t = load<Tokens>(TOKENS);
  return !!t && Date.now() - t.obtained < 60_000;
}

/** Sends the browser to the identity to sign in, and back to this page. */
export const signIn = () => toIdentity({});

/** Sends somebody whom a link let in to the identity, which takes the password that works once and asks for one of their own. */
export const comeIn = (newcomer: Newcomer) => toIdentity({ newcomer });

/** Sends the browser to where the person chooses a new password or connects a phone. The identity asks who it is once more when the sign-in is not fresh. */
export const change = (what: Change) => toIdentity({ change: what });

/** The change a link of an agent's asks for (getMySignIn): /me?change=password. */
export function asked(): Change | undefined {
  const what = new URLSearchParams(location.search).get("change");
  return location.pathname === "/me" && (what === "password" || what === "phone") ? what : undefined;
}

function toIdentity({ newcomer, change, within }: { newcomer?: Newcomer; change?: Change; within?: number }): Promise<never> {
  return depart(async () => {
    const l = await login();
    const back = newcomer ? "/" : asked() ? YOU : location.pathname + location.search + location.hash;
    const pending: Pending = { verifier: random(32), state: random(16), back, ...(within ? { again: true } : {}), ...(newcomer ? { who: newcomer.username, link: location.pathname + location.hash } : {}) };
    const url = await authorization(l, pending, { ...(newcomer ? { login_hint: newcomer.username } : {}), ...(change ? { kc_action: ACTION[change] } : {}), ...(within ? { max_age: maxAge(within) } : {}) });
    // Behind the "#", so no server and no log sees it.
    if (newcomer) url.hash = `first=${newcomer.password}`;
    return { url, keep: () => sessionStorage.setItem(PENDING, JSON.stringify(pending)), named: !!newcomer };
  });
}

/** The address at the identity to sign in at, whose answer brings state back. */
async function authorization(l: Login, { verifier, state }: Pick<Pending, "verifier" | "state">, more: Record<string, string>): Promise<URL> {
  const challenge = b64url(new Uint8Array(await crypto.subtle.digest("SHA-256", new TextEncoder().encode(verifier))));
  const url = new URL(l.authorizationEndpoint);
  url.search = new URLSearchParams({ response_type: "code", client_id: l.clientId, redirect_uri: l.redirectUri, scope: l.scope, state, code_challenge: challenge, code_challenge_method: "S256", ui_locales: LANG, ...more }).toString();
  return url;
}

// What does lasting harm wants a sign-in from a short while ago (E-1142). The
// person makes it at the identity in a small window: the page they are on stays
// as it is. The window comes back to the console's address, hands over what the
// identity said and closes. The code is good for nobody else: what redeems it is
// only in this page's memory.
const BACK = "again-";
const HANDS = "cell.again";
type Handed = { state: string; code?: string | null; error?: string | null; /** It arrived: the window may go. */ got?: true };

/** How old a sign-in may be, in the identity's words. A little less than the platform allows: else it finds one just good enough that was just refused. */
const maxAge = (within: number) => String(Math.max(within - 300, 1));

/** Whether the person signed in a moment ago: asking them again would go round in circles. */
export const justAsked = () => Date.now() / 1000 - (claims().auth_time ?? 0) < 60;

/** Sends the whole page to sign in once more, where no small window opens; confirmed() says so when it is back. */
export const signInAgain = (within: number) => toIdentity({ within });
let again = false;
/** Whether the page just came back from signing in once more; what they were about to do is not done yet. */
export const confirmed = () => again;

export type Once = {
  /** Opens the small window, or brings it back to the front. Only right at a click: later the browser keeps it shut. */
  open: () => Window | null;
  /** They signed in, and this page has the new sign-in. False where somebody else did. */
  done: Promise<boolean>;
  stop: () => void;
};

/** Gets a sign-in no older than so many seconds ready for a click. */
export async function once(within: number): Promise<Once> {
  const l = await login(), mine = { verifier: random(32), state: BACK + random(16) };
  const url = await authorization(l, mine, { max_age: maxAge(within) });
  const hands = new BroadcastChannel(HANDS);
  const done = new Promise<boolean>((yes, no) => {
    hands.onmessage = ({ data }: MessageEvent<Handed>) => {
      if (data.state !== mine.state || data.got) return;
      hands.postMessage({ state: mine.state, got: true } satisfies Handed);
      hands.close();
      const who = claims().sub;
      if (data.code) redeem(l, data.code, mine.verifier).then(() => yes(claims().sub === who), no);
      else no(refused(data.error));
    };
  });
  const width = 480, height = 720;
  const at = Object.entries({ popup: 1, width, height, left: Math.round(screenX + (outerWidth - width) / 2), top: Math.round(screenY + Math.max(0, (outerHeight - height) / 3)) });
  return {
    open: () => {
      const small = window.open(url, "cell-again", at.map((x) => x.join("=")).join());
      small?.focus();
      return small;
    },
    done,
    stop: () => hands.close(),
  };
}

/**
 * In the small window: hands what the identity said to the page that waits for it.
 * False when this page is no such window. It closes by itself; stays() hears
 * whether somebody waited, for a browser that keeps it open.
 */
export function handsOver(stays: (waited: boolean) => void): boolean {
  const params = new URLSearchParams(location.search), state = params.get("state");
  if (!state?.startsWith(BACK)) return false;
  history.replaceState(null, "", "/");
  const hands = new BroadcastChannel(HANDS);
  const over = (waited: boolean) => (clearTimeout(alone), hands.close(), stays(waited));
  const alone = setTimeout(over, 3000, false);
  hands.onmessage = ({ data }: MessageEvent<Handed>) => {
    if (data.state !== state || !data.got) return;
    over(true);
    window.close();
  };
  hands.postMessage({ state, code: params.get("code"), error: params.get("error") } satisfies Handed);
  return true;
}

/** Somebody else is signed in in this browser than the one the link is for: signing them out helps. */
export const SOMEBODY_ELSE = "somebody-else";

const refused = (raw?: string | null) => new LoginError({ error: "The sign-in did not work", detail: "The sign-in service did not let you through. Nothing has changed.", next: [{ text: "Sign in again." }], raw: raw ?? undefined });

/**
 * What the page does first: it takes in what the identity sent it back with, and
 * leaves for the identity when nobody is signed in here. It resolves once
 * somebody is. The address is the person's own again as soon as this returns.
 */
export async function arrive(): Promise<void> {
  const params = new URLSearchParams(location.search), code = params.get("code"), error = params.get("error");
  if (params.has("state") && (code || error)) {
    const pending = load<Pending>(PENDING);
    sessionStorage.removeItem(PENDING);
    // Who turned back on the way in still has their link, and the password it gave works for nobody.
    history.replaceState(null, "", (error && pending?.link) || pending?.back || "/");
    if (error) throw refused(params.get("error_description") ?? error);
    if (!pending || params.get("state") !== pending.state) throw new LoginError({ error: "This sign-in is too old", detail: "It was started in another window, or a while ago.", next: [{ text: "Sign in again." }] });
    await redeem(await login(), code!, pending.verifier);
    // The identity goes on with whoever is signed in in this browser.
    const is = claims().preferred_username;
    if (pending.who && is && is.toLowerCase() !== pending.who.toLowerCase()) {
      sessionStorage.setItem(LINK, pending.link!);
      throw new LoginError({ code: SOMEBODY_ELSE, error: "Somebody else is signed in here", detail: `This browser is signed in as ${is}, and your link is for ${pending.who}.`, next: [{ text: "Sign out and sign in again: your link then opens by itself." }] });
    }
    again = !!pending.again;
    return;
  }
  const link = sessionStorage.getItem(LINK);
  sessionStorage.removeItem(LINK);
  if (link && !lasts()) return location.replace(link), new Promise(() => {});
  const own = asked();
  if (own) await change(own);
  if (!lasts()) await signIn();
}

/** Turns the identity's code into this page's token. */
async function redeem(l: Login, code: string, verifier: string): Promise<void> {
  const r = await fetch(l.tokenEndpoint, {
    method: "POST",
    body: new URLSearchParams({ grant_type: "authorization_code", code, redirect_uri: l.redirectUri, client_id: l.clientId, code_verifier: verifier }),
  }).catch(() => null);
  const body = ((await r?.json().catch(() => ({}))) ?? {}) as Answer & { error_description?: string };
  if (!r?.ok || !body.access_token) throw refused(body.error_description ?? (r ? `HTTP ${r.status} without a token` : "no answer"));
  keep(body);
}

/** Drops this page's token and ends the session at the identity. The token goes even if the identity cannot be reached. */
export async function signOut(): Promise<never> {
  const idToken = load<Tokens>(TOKENS)?.idToken;
  renewal = undefined;
  sessionStorage.removeItem(TOKENS);
  return depart(async () => {
    const url = new URL((await login(false)).endSessionEndpoint);
    if (idToken) url.searchParams.set("id_token_hint", idToken);
    return { url };
  }, true);
}
