// Calls that wait a moment instead of failing. The cell's own mail server
// runs only once somebody needs it (E-797): the first call that does starts
// it and is answered with mail-starts, and the console repeats that call by
// itself until the server is there, so whoever clicked waits once and clicks
// once. And whoever comes too fast (E-437), as with many pages open at once,
// is told when their turn is: the console comes back then, and nobody reads
// about it.

/** Longer than a first start ever takes. */
const PATIENCE = 12 * 60_000;
/** Longer than any page may take. A limit per hour or day (300 invitations) is for the person to read, not to wait for. */
const TURN = 30_000;
const sleep = (ms: number) => new Promise<unknown>((go) => setTimeout(go, ms));

/** Sends, and again when it is its turn: a call that came too fast (429) did nothing yet. */
export async function inTurn(send: () => Promise<Response>, pause = sleep): Promise<Response> {
  const till = Date.now() + TURN;
  for (;;) {
    const a = await send();
    const wait = (Number(a.headers.get("Retry-After")) || 1) * 1000;
    if (a.status !== 429 || Date.now() + wait > till) return a;
    // Those who came too fast together do not come back together.
    await pause(wait + Math.random() * 1000);
  }
}

/**
 * Sends a call when it is its turn, again while the answer is mail-starts.
 * every() signs each further try anew: a start may outlast the login's
 * token. waits hears when the waiting for the mail server begins and ends.
 */
export async function patiently(r: Request, send: (r: Request) => Promise<Response>, every: (r: Request) => Promise<unknown>, waits: (on: boolean) => void, pause = sleep): Promise<Response> {
  const till = Date.now() + PATIENCE;
  let next = r, tries = 0, said = false;
  const turn = () =>
    inTurn(async () => {
      const now = next;
      next = now.clone();
      if (tries++) await every(now);
      return send(now);
    }, pause);
  let a = await turn();
  if (r.method === "GET") return a;
  try {
    while (a.status === 503 && Date.now() < till && ((await a.clone().json().catch(() => null)) as { code?: string } | null)?.code === "mail-starts") {
      if (!said) waits((said = true));
      await pause((Number(a.headers.get("Retry-After")) || 10) * 1000);
      a = await turn();
    }
    return a;
  } finally {
    if (said) waits(false);
  }
}
