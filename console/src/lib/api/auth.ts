// The console's login: OpenID Connect authorization code with PKCE at the
// cell's identity (GET /v0/login says where). Tokens live in sessionStorage,
// so they end with the tab. While a page is open its token is renewed in
// place (E-588); a page that cannot renew it logs in anew, which the identity
// answers without asking while its own session lasts.
import { LANG } from "../languages.ts";
import type { components } from "./schema";
import { forgetDrafts } from "../draft.ts";
import { signInAnswers } from "./starts.ts";

type Login = components["schemas"]["Login"];
type Tokens = { access: string; idToken: string; expires: number };
type Pending = { verifier: string; state: string; back: string; change?: Change; /** They signed in once more for a step that wants it (E-1142). */ again?: true; /** Whose invitation or new account it is. */ who?: string; /** The link they came with, a path of this page. */ link?: string };
/** What a person changes about their own sign-in at the identity (E-933). */
export type Change = "password" | "phone";
const ACTION: Record<Change, string> = { password: "UPDATE_PASSWORD", phone: "CONFIGURE_TOTP" };

const TOKENS = "cell.tokens";
const PENDING = "cell.login";
/** The link somebody came with while another person was signed in here: it opens again once that one is out. */
const LINK = "cell.link";

function random(bytes: number): string {
  return b64url(crypto.getRandomValues(new Uint8Array(bytes)));
}

function b64url(data: Uint8Array): string {
  return btoa(String.fromCharCode(...data)).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

function load<T>(key: string): T | undefined {
  const raw = sessionStorage.getItem(key);
  return raw ? (JSON.parse(raw) as T) : undefined;
}

export class LoginError extends Error {}
/** The browser was signed in as another person when somebody came with a link of their own. */
export class SomebodyElse extends LoginError {}

// The browser is on its way to the identity while a trip is set. Requests
// that find no token meanwhile (a poll, a reload) join it instead of starting
// a second login: that would overwrite the pending one, or turn a sign-out
// back into a sign-in. A sign-out always starts its own trip. Only the latest
// trip leaves and keeps what the identity's answer must match; everyone who
// waits on an older trip gets the latest trip's outcome.
let trip = 0;
let current: Promise<never> | null = null;
let latest: Promise<never> = Promise.resolve() as Promise<never>;

function depart(where: () => Promise<{ url: URL; keep?: () => void; named?: boolean }>, force = false): Promise<never> {
  if (current && !force) return current;
  const mine = ++trip;
  const run = (async (): Promise<never> => {
    try {
      const to = await where();
      if (mine !== trip) return latest;
      to.keep?.();
      if (to.named) {
        // The identity takes the password only from this console's address,
        // which the pages here otherwise never tell.
        Object.assign(document.createElement("a"), { href: to.url.href, referrerPolicy: "origin" }).click();
      } else location.assign(to.url);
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

/**
 * Where to sign in, as the API wrote it into the page when the identity
 * answered (E-1465): good for the moments in which the page opens.
 */
export function told(): Login | undefined {
  const at = performance.now() < 10_000 ? globalThis.document?.getElementById?.("cell-login") : null;
  return at ? (JSON.parse(at.textContent) as Login) : undefined;
}

/** Where to sign in. It waits while the identity is away (E-1056): nobody is sent to an address that does not answer. */
async function login(waits = true): Promise<Login> {
  const known = told();
  if (known) return known;
  const res = await (waits ? signInAnswers() : fetch("/v0/login"));
  if (!res.ok) throw new LoginError(`The sign-in does not answer. The cell may be starting. Try again in a minute. Details: HTTP ${res.status} from /config`);
  return (await res.json()) as Login;
}

/** The current access token, or undefined when a login is needed. */
function token(): string | undefined {
  const t = load<Tokens>(TOKENS);
  return t && t.expires > Date.now() + 30_000 ? t.access : undefined;
}

/** What the sign-in says about the person; nothing where it does not. */
function claims(): { name?: string; sub?: string; preferred_username?: string; auth_time?: number } {
  try {
    const part = load<Tokens>(TOKENS)!.idToken.split(".")[1]!.replace(/-/g, "+").replace(/_/g, "/");
    return JSON.parse(new TextDecoder().decode(Uint8Array.from(atob(part), (c) => c.charCodeAt(0))));
  } catch {
    return {};
  }
}

/** The person's whole name; nothing where the sign-in does not say. */
export const fullName = (): string => claims().name?.trim() ?? "";

/** What the person is called: their first name. */
export const called = () => fullName().split(/\s+/)[0]!;

// What renews the token. Only in this page's memory, never in the storage: it
// outlives the token, and a page loaded again gets its own with its next login.
let renewal: string | undefined;
/**
 * Whether this page keeps its sign-in while somebody works on it. A page that
 * was loaded again has only its short token left: it asks the identity right
 * away, not minutes later in the middle of a half-filled form.
 */
export function lasts(): boolean {
  const t = load<Tokens>(TOKENS);
  return !!token() && (!!renewal || t!.expires > Date.now() + 3600_000);
}
let renewing: Promise<string | undefined> | null = null;

/** The access token, renewed when it is about to end; undefined when a login is needed. */
export async function fresh(): Promise<string | undefined> {
  const t = token();
  if (t || !renewal) return t;
  return (renewing ??= renew(renewal).finally(() => (renewing = null)));
}

async function renew(mine: string): Promise<string | undefined> {
  for (let tries = 1; ; tries++) {
    // A newer console runs on the cell: the login loads it.
    if (await replaced()) return undefined;
    const l = await login();
    // An identity that is away answers through the ingress, which no page may read: a failed fetch.
    const res = await fetch(l.tokenEndpoint, {
      method: "POST",
      body: new URLSearchParams({ grant_type: "refresh_token", refresh_token: mine, client_id: l.clientId }),
    }).catch(() => null);
    const body = (await res?.json().catch(() => ({}))) as Answer | undefined;
    if (renewal !== mine) return undefined; // signed out meanwhile
    if (res?.status === 400 || res?.status === 401) {
      renewal = undefined; // the session ended: the identity decides whether to ask
      return undefined;
    }
    if (res?.ok && body?.access_token) return keep(body, mine);
    // That says nothing about the session, which stays: again in a moment.
    if (tries === TRIES) throw new LoginError(`The sign-in does not answer right now. You stay signed in, and nothing is lost. Try again in a minute. Details: ${res ? `HTTP ${res.status}` : "no answer"} at the renewal`);
    await new Promise((r) => setTimeout(r, 5000));
  }
}
/** How often a renewal is tried, five seconds apart: login() waits as long as the cell itself finds the identity away. */
const TRIES = 5;

/** Whether the cell serves another console than the one this page runs. */
async function replaced(): Promise<boolean> {
  const runs = document.querySelector('script[type="module"][src]')?.getAttribute("src");
  const res = await fetch("/");
  return !!runs && res.ok && !(await res.text()).includes(runs);
}

type Answer = { access_token?: string; id_token?: string; refresh_token?: string; expires_in?: number; error_description?: string };

/** Keeps what the identity gave; with before, a renewal by that token, which is no new login: once it is refused, a login helps. */
function keep(a: Answer, before?: string): string {
  const tokens: Tokens = { access: a.access_token!, idToken: a.id_token ?? "", expires: Date.now() + (a.expires_in ?? 300) * 1000 };
  if (!before) obtained = Date.now();
  sessionStorage.setItem(TOKENS, JSON.stringify(tokens));
  renewal = a.refresh_token ?? before;
  return tokens.access;
}

let obtained = 0;
/**
 * Whether this page itself got its token from a login in the last minute. If
 * the API refuses such a token, a new login would only bring the same answer.
 * One it found in the tab says nothing: whoever was here before may have
 * signed out since (E-1146).
 */
export const justSignedIn = (): boolean => Date.now() - obtained < 60_000;

let round: boolean | undefined;
/** Whether a refused token led to the login within this minute already: once more would only go in circles. */
export function circles(): boolean {
  if (round === undefined) {
    round = Date.now() - Number(sessionStorage.getItem("cell.again")) < 60_000;
    sessionStorage.setItem("cell.again", String(Date.now()));
  }
  return round;
}

/**
 * Sends the browser to the identity's login. Someone who just got their
 * account (E-681) brings its one-time password along, after the # where no
 * server and no log sees it: the login page takes it from there and asks for
 * one of their own (deploy/base/identity-theme/login.template.ftl). They come
 * back to the setup, or to back.
 */
export async function signIn(newcomer?: { username: string; password: string }, back = "/setup"): Promise<never> {
  return toIdentity({ newcomer, back });
}

/**
 * Sends the browser to where the person chooses a new password or connects a
 * phone. The identity asks who it is once more when the sign-in is not fresh,
 * and sends them back to Settings.
 */
export async function change(what: Change): Promise<never> {
  return toIdentity({ change: what });
}

/** The change a link asks for (getMySignIn): /me?change=password. */
export function asked(): Change | undefined {
  const what = new URLSearchParams(location.search).get("change");
  return location.pathname === "/me" && (what === "password" || what === "phone") ? what : undefined;
}

/** What the person just changed at the identity, for Settings to say once. */
let changed: Change | undefined;
export function justChanged(): Change | undefined {
  const c = changed;
  changed = undefined;
  return c;
}

async function toIdentity({ newcomer, back, change, within }: { back?: string; newcomer?: { username: string; password: string }; change?: Change; within?: number }): Promise<never> {
  return depart(async () => {
    const l = await login();
    const pending: Pending = { verifier: random(32), state: random(16), back: newcomer ? back! : change ? "/me" : location.pathname + location.search + location.hash, change, ...(within ? { again: true } : {}), ...(newcomer ? { who: newcomer.username, link: location.pathname + location.hash } : {}) };
    const url = await authorization(l, pending, {
      ...(newcomer ? { login_hint: newcomer.username } : {}),
      ...(change ? { kc_action: ACTION[change] } : {}),
      ...(within ? { max_age: maxAge(within) } : {}),
    });
    if (newcomer) url.hash = `first=${newcomer.password}`;
    return { url, keep: () => sessionStorage.setItem(PENDING, JSON.stringify(pending)), named: !!newcomer };
  });
}

/** The address at the identity to sign in at, whose answer brings state back. */
async function authorization(l: Login, { verifier, state }: Pick<Pending, "verifier" | "state">, more: Record<string, string>): Promise<URL> {
  const challenge = b64url(new Uint8Array(await crypto.subtle.digest("SHA-256", new TextEncoder().encode(verifier))));
  const url = new URL(l.authorizationEndpoint);
  url.search = new URLSearchParams({
    response_type: "code", client_id: l.clientId, redirect_uri: l.redirectUri, scope: l.scope,
    state, code_challenge: challenge, code_challenge_method: "S256", ui_locales: LANG, ...more,
  }).toString();
  return url;
}

// What does lasting harm wants a sign-in from a short while ago (E-1142). The
// person makes it at the identity, never here, in a small window: the page
// they are on stays as it is. The window comes back to the console's address,
// hands over what the identity said and closes. The code is good for nobody
// else: what redeems it is only in this page's memory.
const BACK = "again-";
const HANDS = "cell.again";
type Handed = { state: string; code?: string | null; error?: string | null; /** It arrived: the window may go. */ got?: true };

/** How old a sign-in may be, in the identity's words. A little less than the platform allows: else it finds one just good enough that was just refused. */
const maxAge = (within: number) => String(Math.max(within - 300, 1));

/** Whether the person signed in a moment ago: asking them again would go round in circles. */
export const justAsked = () => Date.now() / 1000 - (claims().auth_time ?? 0) < 60;

/** Sends the whole page to sign in once more, where no small window opens; confirmed() says so when it is back. */
export const signInAgain = (within: number): Promise<never> => toIdentity({ within });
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
      else no(refusal(data.error));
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
 * In the small window: hands what the identity said to the page that waits for
 * it. False when this page is no such window. It closes by itself; stays()
 * hears whether somebody waited, for a browser that keeps it open.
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

const refusal = (error?: string | null, said?: string | null) => new LoginError(said || `The sign-in did not work. The sign-in service said no. Try again. Details: ${error}`);

/** Where the identity sends the browser back from signing in the person's own assistant (E-504): the code there is the assistant's, its page takes it. */
const ASSISTANT_RETURN = "/assistant";

/** Whether the page has nothing to show before the identity said who is here: no code comes with it, and neither a sign-in is left from before nor a link that waits to open (linkAgain). */
export const leaves = () => !lasts() && !asked() && !sessionStorage.getItem(LINK) && !["/welcome", "/invite"].includes(location.pathname) && !["code", "error", "state"].some((k) => new URLSearchParams(location.search).has(k));

/**
 * Finishes a login when the identity sent the browser back with a code.
 * Returns false when the page was not opened by a login. The page begins it
 * before its code is here (boot.ts), and the console hears how it ended.
 */
export const finishSignIn = (): Promise<boolean> => (finishing ??= finish());
let finishing: Promise<boolean> | undefined;
async function finish(): Promise<boolean> {
  const params = new URLSearchParams(location.search);
  const code = params.get("code"), error = params.get("error");
  // What comes back to the small window is for the page that waits for it (handsOver).
  if ((!code && !error) || location.pathname === ASSISTANT_RETURN || params.get("state")?.startsWith(BACK)) return false;
  const pending = load<Pending>(PENDING);
  sessionStorage.removeItem(PENDING);
  history.replaceState(null, "", pending?.back ?? "/");
  if (error) throw refusal(error, params.get("error_description"));
  if (!pending || params.get("state") !== pending.state) throw new LoginError("This sign-in is too old. It was started in another window, or a while ago. Sign in again.");
  await redeem(await login(), code!, pending.verifier);
  // The identity goes on with whoever is signed in in this browser.
  const is = claims().preferred_username;
  if (pending.who && is && is.toLowerCase() !== pending.who.toLowerCase()) {
    if (pending.link) sessionStorage.setItem(LINK, pending.link);
    throw new SomebodyElse(`This browser is signed in as ${is}, so your link led to that account. Sign out and go on from there: your link opens again by itself.`);
  }
  again = !!pending.again;
  // The identity says whether they went through with it or turned back.
  if (pending.change && params.get("kc_action_status") === "success") changed = pending.change;
  return true;
}

/** The link that waited until somebody else was signed out here, once. */
export function linkAgain(): string | null {
  const link = sessionStorage.getItem(LINK);
  sessionStorage.removeItem(LINK);
  return lasts() ? null : link;
}

/** Turns the identity's code into this page's tokens. */
async function redeem(l: Login, code: string, verifier: string): Promise<void> {
  const res = await fetch(l.tokenEndpoint, {
    method: "POST",
    body: new URLSearchParams({ grant_type: "authorization_code", code, redirect_uri: l.redirectUri, client_id: l.clientId, code_verifier: verifier }),
  });
  const body = (await res.json().catch(() => ({}))) as Answer;
  if (!res.ok || !body.access_token) throw new LoginError(body.error_description || `The sign-in did not work. The last step of it failed. Try again. Details: HTTP ${res.status} without a token`);
  keep(body);
}

/**
 * Drops the console's token and ends its session at the identity. The
 * token goes even if the identity cannot be reached.
 */
export async function signOut(): Promise<never> {
  const idToken = load<Tokens>(TOKENS)?.idToken;
  renewal = undefined;
  sessionStorage.removeItem(TOKENS);
  forgetDrafts();
  // Going back would show this page as it stood, to whoever sits here next (E-1146).
  globalThis.addEventListener?.("pageshow", (e) => e.persisted && location.reload());
  return depart(async () => {
    const url = new URL((await login(false)).endSessionEndpoint);
    if (idToken) url.searchParams.set("id_token_hint", idToken);
    return { url };
  }, true);
}
