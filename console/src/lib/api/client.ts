// The platform API, typed from api/openapi.yaml. Every request carries the
// login's token; without one (or when the API refuses it) the browser goes
// to the login, unless the token is brand new (then the API's answer is
// shown instead of logging in again and again).
import createClient, { type Middleware } from "openapi-fetch";
import type { components, paths } from "./schema";
import { fresh, justAsked, justSignedIn, LoginError, circles, signIn, signInAgain } from "./auth.ts";
import { forget, read, remember } from "./memory.ts";
import { untilStarted } from "./starts.ts";
import { LANG } from "../languages.ts";

export type Caller = components["schemas"]["Caller"];

/** Hears the people and the groups whenever a page read them: what each is called (E-911). */
let names: (x: { users?: components["schemas"]["User"][]; groups?: components["schemas"]["Group"][] }) => void = () => {};
export const onNames = (f: typeof names) => (names = f);
const NAMED: Record<string, "users" | "groups"> = { "/v0/users": "users", "/v0/groups": "groups" };

// An account that signs in no more, closed or locked while its page was open:
// the sign-in would refuse the person, so the API's words end the page.
const ENDED = new Set(["account-closed", "account-locked", "guest-closed"]);
export const isEnded = (e: unknown): e is ApiError => e instanceof ApiError && ENDED.has(e.problem.code);
let ended: (e: ApiError) => void = () => {};
/** Hears that the person's account signs in no more. */
export const onEnded = (f: typeof ended) => (ended = f);

// A step that does lasting harm wants a sign-in from a short while ago (E-1142).
// The person makes it in place, and the same call goes out once more.
let asksWho: (why: Problem, within: number, from: Element | null) => Promise<boolean> = async () => false;
/** Hears that a step waits for the person to sign in once more; true once they did. */
export const onWho = (f: typeof asksWho) => (asksWho = f);
/** What a call is that waits for them, as it was before it went out, and what they pressed for it. */
const again = new WeakMap<Request, { same: Request; from: Element | null }>();
/** How old the sign-in may be at most, in seconds (RFC 9470). */
const within = (r: Response) => Number(/max_age="?(\d+)/.exec(r.headers.get("WWW-Authenticate") ?? "")?.[1]) || 3600;
/** The person did not sign in once more: nothing went wrong, and nothing happened. */
export const isLeft = (e: unknown) => e instanceof ApiError && e.problem.code === "not-confirmed";
/** It is not theirs to read or do: a page leaves it out, as nothing went wrong. */
export const isForbidden = (e: unknown) => e instanceof ApiError && e.problem.code === "forbidden";

let taken = false; // the platform took a token of this page

const auth: Middleware = {
  async onRequest({ request }) {
    const from = document.activeElement;
    const t = await fresh();
    if (!t) return signIn();
    request.headers.set("Authorization", `Bearer ${t}`);
    // The answers speak the language of this page (E-1134, E-1135). What the
    // browser itself reads is how the platform learns the person's at their
    // first whoami (E-1130), so that one stays.
    if (!request.url.endsWith("/v0/whoami")) request.headers.set("Accept-Language", LANG);
    if (request.method !== "GET") again.set(request, { same: request.clone(), from });
    return request;
  },
  async onResponse({ request, response, options }) {
    if (request.method !== "GET") forget();
    const named = NAMED[new URL(request.url).pathname];
    if (named && request.method === "GET" && response.ok) names({ [named]: await response.clone().json() });
    if (response.status !== 401) {
      taken ||= response.ok;
      return undefined;
    }
    const body = (await response.clone().json().catch(() => ({}))) as Partial<Problem>;
    const said: Problem = { ...body, error: body.error ?? "", code: body.code ?? "" }, why = new ApiError(said);
    if (isEnded(why)) {
      ended(why);
      throw why;
    }
    // Signed in too long ago for this. What a page only reads opens anew with
    // the sign-in; what the person does waits for it right here.
    if (body.code === "sign-in-again") {
      const waits = again.get(request);
      if (waits) {
        const { same, from } = waits;
        if (!(await asksWho(said, within(response), from))) throw new ApiError({ error: "Nothing has changed", code: "not-confirmed", detail: "You did not sign in once more, so I left everything as it was." });
        same.headers.set("Authorization", `Bearer ${await fresh()}`);
        const now = await options.fetch(same);
        forget();
        return now;
      }
      if (!justAsked()) return signInAgain(within(response));
    }
    // It never took this new token: another login would loop. One it took until now has ended (E-1146).
    if (justSignedIn() && (!taken || circles())) {
      throw new LoginError(`The cell does not accept your sign-in. You signed in, but the platform does not know the account yet. Ask an admin. Details: ${body.error ?? "HTTP 401"}`);
    }
    return signIn();
  },
  onError: ({ request, error }) => {
    const e = noAnswer(error);
    if (e instanceof ApiError) e.away = request.method === "GET";
    return e;
  },
};

const signed = async (r: Request) => {
  const t = await fresh();
  if (t) r.headers.set("Authorization", `Bearer ${t}`);
};

const client = (ask: (r: Request) => Promise<Response>) => {
  const c = createClient<paths>({ baseUrl: location.origin, fetch: (r) => untilStarted(r, ask, signed) });
  c.use(auth);
  return c;
};
export const api = client((r) => read(r));
export type Api = typeof api;

/** The API for who has no account yet: the link they hold is their token (E-681). */
export const linked = (token: string) => createClient<paths>({ baseUrl: location.origin, headers: { Authorization: `Bearer ${token}`, "Accept-Language": LANG }, fetch: (r) => untilStarted(r, (x) => fetch(x), async () => {}, () => {}) });

/**
 * The same API for a page that opens: first answers with what is kept in
 * memory, then asks again only for what of it was old (old() says whether
 * any was).
 */
export function recalled(): { first: Api; then: Api; old: () => boolean } {
  let old = false;
  const born = Date.now();
  return { first: client((r) => remember(r, () => (old = true))), then: client((r) => read(r, born)), old: () => old };
}

/** A failure as the API answers it (E-519). */
export type Problem = components["schemas"]["Error"];

/**
 * A failure the API answered. Its message is the whole of it in sentences,
 * for a view that shows text alone; Failure.svelte lays out the parts.
 */
export class ApiError extends Error {
  readonly problem: Problem;
  /** Nothing answered what was only read: asking again does no harm, so Failure.svelte does it by itself. */
  away = false;
  constructor(problem: Problem) {
    super(sentences(problem.error, problem.detail, ...(problem.next ?? []).map((s) => s.text)));
    this.problem = problem;
  }
}

/** A request that never got an answer (the cell is off, the internet is) as a failure people can read; anything else as it is. */
export const noAnswer = (e: unknown): Error =>
  e instanceof TypeError && /fetch|network|load failed/i.test(e.message)
    ? new ApiError({
        error: "The cell does not answer",
        code: "unavailable",
        detail: "Either your internet is down, or the cell itself is. Nothing you did caused it.",
        next: [{ text: "Open another website: if that does not work either, it is your internet." }, { text: "If it does, the machine the cell runs on may be off or stuck: restart it at its provider." }],
        raw: e.message,
      })
    : e instanceof Error ? e : new Error(String(e));

const sentences = (...parts: (string | undefined)[]) =>
  parts
    .map((p) => p?.trim())
    .filter(Boolean)
    .map((p) => (/[.?!:]$/.test(p!) ? p : `${p}.`))
    .join(" ");

/** Turns an API answer into its data or throws its failure. */
export function must<T>(r: { data?: T; error?: unknown; response: Response }): T {
  // 204 No Content (a removal) is a success without a body.
  if (r.data !== undefined || r.response.status === 204) return r.data as T;
  const p = r.error as Partial<Problem> | undefined;
  if (typeof p?.error === "string") throw new ApiError({ ...p, error: p.error, code: p.code ?? "unknown" });
  // No failure in the API's shape: a proxy in front of it answered, or it restarts.
  throw new ApiError({
    error: "The platform did not answer",
    code: "unavailable",
    detail: "It may be starting up after an update. Your apps run on meanwhile.",
    next: [{ text: "Try again in a minute." }],
    raw: `HTTP ${r.response.status} without a body the API writes`,
  });
}

let caller: Caller | undefined;
/** Who signed in, for the parts of the console that act on their behalf. */
export const setCaller = (c: Caller) => (caller = c);
export const signedIn = () => caller;

type Proposal = components["schemas"]["TaskProposal"];
const isProposal = (d: object): d is Proposal => "operation" in d && "credentials" in d;

/** must for a setting: a person's call applies it, only an agent's comes back as a proposal (E-202). */
export function applied<T extends object>(r: { data?: T | Proposal; error?: unknown; response: Response }): T {
  const d = must(r);
  if (isProposal(d)) throw new Error("The API kept the setting as a proposal instead of applying it.");
  return d;
}
