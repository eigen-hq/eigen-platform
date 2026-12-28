// What the cell answers while a part of it is away for a moment, though the
// same call works soon: its own mail server, which the first call that needs
// it starts (E-797, mail-starts), the sign-in while it restarts (E-1056,
// sign-in-away) and every change while an update is at the cell's data (E-1580,
// updating); of the last two nothing was done yet. The console repeats such a
// call by itself, so whoever clicked waits once and clicks once. And whoever
// comes too fast (E-437), as with many pages open at once, is told when their
// turn is: the console comes back then, and nobody reads about it.

/** Longer than a first start ever takes. */
const PATIENCE = 12 * 60_000;
/** Longer than any page may take. A limit per hour or day (300 invitations) is for the person to read, not to wait for. */
const TURN = 30_000;
/** How often a call is repeated once the sign-in answers again: one that still hears it is away has a failure of its own. */
const TRIES = 2;
export type Away = "mail" | "signin" | "update";
const CODES: Record<string, Away> = { "mail-starts": "mail", "sign-in-away": "signin", updating: "update" };

/** Hears when a call begins to wait for one of them and when that ends; the shell says so. */
let hears: (on: boolean, what: Away) => void = () => {};
export const onAway = (f: typeof hears) => (hears = f);
type Pause = (ms: number) => Promise<unknown>;
const sleep: Pause = (ms) => new Promise((go) => setTimeout(go, ms));
/** How long the answer says to wait. */
const asLongAs = (a: Response, usually = 10) => (Number(a.headers.get("Retry-After")) || usually) * 1000;

/** Sends, and again when it is its turn: a call that came too fast (429) did nothing yet. */
export async function inTurn(send: () => Promise<Response>, pause = sleep): Promise<Response> {
  const till = Date.now() + TURN;
  for (;;) {
    const a = await send(), wait = asLongAs(a, 1);
    if (a.status !== 429 || Date.now() + wait > till) return a;
    // Those who came too fast together do not come back together.
    await pause(wait + Math.random() * 1000);
  }
}

/** What an answer waits for. A read never starts the mail server, so it does not wait for it. */
async function away(a: Response, reads: boolean): Promise<Away | undefined> {
  if (a.status !== 503) return undefined;
  const what = CODES[((await a.clone().json().catch(() => null)) as { code?: string } | null)?.code ?? ""];
  return reads && what === "mail" ? undefined : what;
}

/** Asks until the answer is one, or patience ends. rest waits between two tries; without one to wait for, the answer stands. */
async function until(ask: () => Promise<Response>, reads: boolean, waits: typeof hears, rest: (what: Away, a: Response) => Promise<unknown> | undefined): Promise<Response> {
  const till = Date.now() + PATIENCE;
  let said: Away | undefined;
  try {
    for (;;) {
      const a = await ask(), what = await away(a, reads);
      if (said && said !== what) waits(false, said);
      if (what && said !== what) waits(true, what);
      said = what;
      const wait = what && Date.now() <= till ? rest(what, a) : undefined;
      if (!wait) return a;
      await wait;
    }
  } finally {
    if (said) waits(false, said);
  }
}

/** Where to sign in, once the sign-in answers. It needs no token and waits for no other call, so a call that waits may need it itself, to renew its token. */
export const signInAnswers = (waits = hears, pause = sleep): Promise<Response> => until(() => inTurn(() => fetch("/v0/login"), pause), true, waits, (_, a) => pause(asLongAs(a)));

/** While the sign-in is away one asks whether it is back, and every call that needs it waits for that one. */
let asks: Promise<unknown> | null = null;
const signInBack = (a: Response, pause: Pause) =>
  (asks ??= pause(asLongAs(a))
    .then(() => signInAnswers(() => {}, pause))
    .catch(() => {}) // no answer at all: the calls find out themselves
    .finally(() => (asks = null)));

/** Sends a call when it is its turn, and that way. every() signs each further try anew: the wait may outlast the login's token. */
export function untilStarted(r: Request, send: (r: Request) => Promise<Response>, every: (r: Request) => Promise<unknown>, waits = hears, pause = sleep): Promise<Response> {
  let next = r, tries = 0, back = 0;
  return until(
    () =>
      inTurn(async () => {
        const now = next;
        next = now.clone();
        if (tries++) await every(now);
        return send(now);
      }, pause),
    r.method === "GET",
    waits,
    (what, a) => (what !== "signin" ? pause(asLongAs(a)) : back++ < TRIES ? signInBack(a, pause) : undefined),
  );
}
