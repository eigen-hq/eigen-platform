// What the cell answers while a part of it is away for a moment, though the
// same call works soon: its own mail server, which the first call that needs
// it starts (E-797, mail-starts), and the sign-in while it restarts (E-1056,
// sign-in-away: nothing of the call was done). The console repeats such a
// call by itself, so whoever clicked waits once and clicks once.

/** Longer than a first start ever takes. */
const PATIENCE = 12 * 60_000;
export type Away = "mail" | "signin";
const CODES: Record<string, Away> = { "mail-starts": "mail", "sign-in-away": "signin" };

/** Hears when a call begins to wait for one of them and when that ends; the shell says so. */
let hears: (on: boolean, what: Away) => void = () => {};
export const onAway = (f: typeof hears) => (hears = f);
const sleep = (ms: number) => new Promise((go) => setTimeout(go, ms));

/** What an answer waits for. A read never starts the mail server, so it does not wait for it. */
async function away(a: Response, reads: boolean): Promise<Away | undefined> {
  if (a.status !== 503) return undefined;
  const what = CODES[((await a.clone().json().catch(() => null)) as { code?: string } | null)?.code ?? ""];
  return reads && what === "mail" ? undefined : what;
}

/** While the sign-in is away one call asks for it; every other waits for that one. */
let asks: Promise<void> | null = null;

/** Asks until the answer is one, or patience ends. */
export async function untilBack(ask: () => Promise<Response>, reads = true, waits = hears, pause: (ms: number) => Promise<unknown> = sleep): Promise<Response> {
  const till = Date.now() + PATIENCE;
  let said: Away | undefined, first: (() => void) | undefined;
  const over = () => (first?.(), (first = undefined));
  try {
    for (;;) {
      const a = await ask(), what = await away(a, reads);
      if (what !== "signin") over();
      if (said && said !== what) waits(false, said);
      if (what && said !== what) waits(true, what);
      said = what;
      if (!what || Date.now() > till) return a;
      if (what === "signin" && asks && !first) await asks;
      else {
        if (what === "signin") asks ??= new Promise((go) => (first = () => ((asks = null), go())));
        await pause((Number(a.headers.get("Retry-After")) || 10) * 1000);
      }
    }
  } finally {
    over();
    if (said) waits(false, said);
  }
}

/** Sends a call that way. every() signs each try anew: the wait may outlast the login's token. */
export function untilStarted(r: Request, send: (r: Request) => Promise<Response>, every: (r: Request) => Promise<unknown>, waits = hears, pause = sleep): Promise<Response> {
  let next = r, tries = 0;
  return untilBack(async () => {
    const now = next;
    next = now.clone();
    if (tries++) await every(now);
    return send(now);
  }, r.method === "GET", waits, pause);
}
