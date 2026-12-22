// The cell's own mail server runs only once somebody needs it (E-796). The
// first call that does starts it and is answered with mail-starts: the
// console repeats that call by itself until the server is there, so whoever
// clicked waits once and clicks once.

/** Longer than a first start ever takes. */
const PATIENCE = 12 * 60_000;

/**
 * Sends a call, again while the answer is mail-starts. every() signs each
 * try anew: a start may outlast the login's token. waits hears when the
 * waiting begins and ends.
 */
export async function untilStarted(r: Request, send: (r: Request) => Promise<Response>, every: (r: Request) => Promise<unknown>, waits: (on: boolean) => void, pause = (ms: number) => new Promise((go) => setTimeout(go, ms))): Promise<Response> {
  if (r.method === "GET") return send(r);
  const till = Date.now() + PATIENCE;
  let again = r.clone(), a = await send(r), said = false;
  try {
    while (a.status === 503 && Date.now() < till && ((await a.clone().json().catch(() => null)) as { code?: string } | null)?.code === "mail-starts") {
      if (!said) waits((said = true));
      await pause((Number(a.headers.get("Retry-After")) || 10) * 1000);
      const now = again;
      again = now.clone();
      await every(now);
      a = await send(now);
    }
    return a;
  } finally {
    if (said) waits(false);
  }
}
