// Every call to the platform goes out here, with the token of who is signed in.
// Without one, or when the platform refuses it, the page goes to the sign-in;
// unless the token is brand new, for then it would go there again and again.
import { LANG } from "../lang.ts";
import { fresh, justAsked, justSignedIn, LoginError, signIn, signInAgain } from "./auth.ts";
import type { Failure } from "./read.svelte";
import { untilStarted } from "./starts.ts";

/** An account that signs in no more, closed or locked while its page was open: the sign-in would refuse the person, so the platform's words end the page. */
const ENDED = new Set(["account-closed", "account-locked", "guest-closed"]);
let ended: (why: Failure) => void = () => {};
export const onEnded = (f: typeof ended) => (ended = f);

let asks: (why: Failure, within: number) => Promise<boolean> = async () => false;
/** Hears that a step waits for the person to sign in once more (E-1142); true once they did. */
export const onWho = (f: typeof asks) => (asks = f);

/** They did not sign in once more: nothing went wrong, and nothing happened. */
const LEFT = "not-confirmed";
export const isLeft = (f: Failure) => f.code === LEFT;

/** How old the sign-in may be at most, in seconds (RFC 9470). */
const within = (r: Response) => Number(/max_age="?(\d+)/.exec(r.headers.get("WWW-Authenticate") ?? "")?.[1]) || 3600;

const sign = async (r: Request) => {
  const t = await fresh();
  if (!t) return signIn();
  r.headers.set("Authorization", `Bearer ${t}`);
};
const out = async (r: Request) => (await sign(r), untilStarted(r, (x) => fetch(x), sign));

/**
 * What somebody without an account may ask: the link they hold is their token
 * (E-681, E-1132), so nobody is sent to the sign-in. Throws what the platform says.
 */
export async function byLink<T>(method: "GET" | "POST", path: string, link: string, body?: object): Promise<T> {
  const r = new Request(new URL(path, location.origin), { method, headers: { Accept: "application/json", "Accept-Language": LANG, Authorization: `Bearer ${link}`, ...(body && { "Content-Type": "application/json" }) }, body: body && JSON.stringify(body) });
  const answer = await untilStarted(r, (x) => fetch(x), async () => {}).catch((e: unknown) => String(e));
  const said = typeof answer === "string" ? undefined : ((await answer.json().catch(() => undefined)) as (T & Partial<Failure>) | undefined);
  if (typeof answer !== "string" && answer.ok && said) return said;
  throw new LoginError(said?.error ? (said as Failure) : { error: "The platform does not answer", detail: "Nothing is lost, and your link still works.", next: [{ text: "Try again in a minute." }], raw: typeof answer === "string" ? answer : `HTTP ${answer.status} from ${path}` });
}

/** Sends it as the person who is signed in. A page that leaves for the sign-in never gets an answer. */
export async function call(path: string, { headers, ...init }: RequestInit = {}): Promise<Response> {
  const r = new Request(new URL(path, location.origin), { ...init, headers: { Accept: "application/json", "Accept-Language": LANG, ...(headers as Record<string, string>) } });
  // The platform learns a person's language from the browser itself, at their first whoami (E-1130).
  if (path === "/v0/whoami") r.headers.delete("Accept-Language");
  const same = r.clone(), answer = await out(r);
  if (answer.status !== 401) return answer;
  const why = (await answer.clone().json().catch(() => ({}))) as Failure;
  if (ENDED.has(why.code ?? "")) return ended(why), new Promise(() => {});
  // Signed in too long ago for this. What a page only reads opens anew with the
  // sign-in; what the person does waits for it right here, and goes out once more.
  if (why.code === "sign-in-again") {
    if (r.method !== "GET") {
      if (await asks(why, within(answer))) return out(same);
      throw new LoginError({ code: LEFT, error: "Nothing has changed", detail: "You did not sign in once more, so everything stays as it was." });
    }
    if (!justAsked()) return signInAgain(within(answer));
  }
  if (justSignedIn()) throw new LoginError({ error: "The platform does not accept your sign-in", detail: "You signed in, but it does not know your account yet.", next: [{ text: "Ask an admin." }], raw: why.error });
  return signIn();
}
