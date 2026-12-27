// What the API answered, kept in memory while the console is open (E-584):
// a page a person comes back to shows what it last knew at once and reads
// again behind it. Two readers of the same thing share one request. Never
// on disk: it is the company's data. Anything a person changes puts all of it
// out of sight, so nobody sees the state from before their own click. What is
// asked again comes only when it is another than before (E-1230): the API
// knows an answer by its tag and says "the same" without sending it.
type Kept = { body: string; type: string; at: number; tag?: string; /** From before the person's own change: only good to compare with. */ gone?: boolean };

const kept = new Map<string, Kept>();
const flying = new Map<string, Promise<Kept | null>>();
/** An answer this young is the newest there is: what App, page and tile ask at once. */
const FRESH = 2500;
/** An older one is not worth showing even for a moment. */
const OLD = 20 * 60_000;
let since = 0;
let writes = 0;

// Streams, downloads and logs pass through untouched. An app's own events are a list like any other.
const passes = (r: Request) => r.method !== "GET" || /\/v0\/events(\?|$)|\/(stream|download|content|logs)(\?|$)|\/attachments\//.test(r.url);
const say = (k: Kept) => new Response(k.body, { status: 200, headers: { "Content-Type": k.type } });

/** Something changed on the cell: what is kept may still show for a moment, but is asked again. */
export function changed() {
  since = Date.now();
  flying.clear();
}
/** The person changed something: nothing from before it shows again. */
export function forget() {
  writes++;
  for (const [url, k] of kept) {
    if (k.tag && Date.now() - k.at < OLD) k.gone = true;
    else kept.delete(url);
  }
  changed();
}
/** What is kept and may show. */
const shown = (url: string) => {
  const k = kept.get(url);
  return k?.gone ? undefined : k;
};

/** Asks the API, or shares the answer of the same question asked just now (or since a moment given). */
export async function read(r: Request, young = Date.now() - FRESH): Promise<Response> {
  if (passes(r)) return fetch(r);
  const k = shown(r.url);
  if (k && k.at >= since && k.at >= young) return say(k);
  // No await without one under way: two that ask in the same moment would both find none.
  const going = flying.get(r.url), same = going && (await going.catch(() => null));
  if (same) return say(same);
  let raw: Response | undefined;
  const at = Date.now(), mine = writes;
  const ask = (async () => {
    const before = kept.get(r.url);
    const q = new Request(r, { cache: "no-store" });
    if (before?.tag) q.headers.set("If-None-Match", before.tag);
    raw = await fetch(q);
    if (raw.status === 304 && before) {
      const a = { ...before, at, gone: false };
      if (mine === writes) kept.set(r.url, a);
      return a;
    }
    const type = raw.headers.get("Content-Type") ?? "";
    if (raw.status !== 200 || !type.includes("json") || raw.headers.get("Cache-Control")?.includes("no-store")) return null;
    const a: Kept = { body: await raw.text(), type, at, tag: raw.headers.get("ETag") ?? undefined };
    if (mine === writes) kept.set(r.url, a);
    return a;
  })();
  flying.set(r.url, ask);
  const done = () => void (flying.get(r.url) === ask && flying.delete(r.url));
  ask.then(done, done);
  const a = await ask;
  return a ? say(a) : raw!;
}

/** Answers with what is kept, however old (old() then hears of it), else asks. */
export function remember(r: Request, old: () => void): Promise<Response> {
  learn(r.url);
  const k = shown(r.url);
  if (!k || Date.now() - k.at > OLD) return read(r);
  if (k.at < since || Date.now() - k.at >= FRESH) old();
  return Promise.resolve(say(k));
}

// Which reads each page makes, so they can be made before it opens. Only
// the paths are stored, with * for the item (/apps/* reads /v0/apps/*).
const PATHS = "cell.opened";
/** Of the pages opened in this browser. */
let learnt: Record<string, string[]> = {};
/** Of those that never were. */
let taught: Record<string, string[]> = {};
let page = "", item = "";
try {
  learnt = JSON.parse(localStorage.getItem(PATHS) ?? "{}") as typeof learnt;
} catch {
  learnt = {}; // none, or broken: the pages teach it anew
}
const split = (path: string) => {
  const [, first = "", rest = ""] = /^\/([^/]*)(?:\/(.+))?$/.exec(path.replace(/[?#].*/, "")) ?? [];
  return { page: rest ? `/${first}/*` : `/${first}`, item: rest };
};

/** A page opens: what it reads from here on is what it needs. A part of it that opens later adds to that. */
export function opens(path: string) {
  const to = split(path);
  if (to.page !== page) learnt[to.page] = [];
  ({ page, item } = to);
}
/** What pages read that were never opened in this browser. */
export function teach(reads: Record<string, string[]>) {
  taught = reads;
}
function learn(url: string) {
  const path = url.replace(/^https?:\/\/[^/]+/, ""), at = item ? path.replace(item, "*") : path;
  const list = (learnt[page] ??= []);
  // One with a moment in it ("since …") is never asked the same way again; one with a day is, that day.
  if (list.includes(at) || list.length >= 40 || /\d{4}-\d\d-\d\dT(?!00(:|%3A)00(:|%3A)00)/.test(at)) return;
  list.push(at);
  try {
    localStorage.setItem(PATHS, JSON.stringify(learnt));
  } catch {
    // Private mode or a full store: the pages load as they did without it.
  }
}
/** What a page will read that is not kept yet. */
export function needs(path: string): string[] {
  const to = split(path);
  return (learnt[to.page] ?? taught[to.page] ?? []).map((p) => location.origin + p.replace("*", to.item)).filter((u) => !shown(u) && !flying.has(u));
}
/** What the frame around every page reads, for who was here last. */
const FRAME = "cell.frame";
export function frames(paths: string[]) {
  try {
    localStorage.setItem(FRAME, JSON.stringify(paths));
  } catch {
    // As above: the frame loads as it did without it.
  }
}
/**
 * Asks what the page at a path and the frame around it will read, while
 * their code is still on its way (E-1465). Who was never here in this browser
 * has nothing to ask yet; what fails, the page asks again and says.
 */
export function ahead(path: string, headers: HeadersInit) {
  let frame: string[] = [];
  try {
    frame = JSON.parse(localStorage.getItem(FRAME) ?? "[]") as string[];
  } catch {
    // Broken: the next visit has it again.
  }
  for (const url of new Set([...frame.map((p) => location.origin + p), ...needs(path)])) read(new Request(url, { headers })).catch(() => {});
}
/** The pages opened before, without those of a single item. */
export const pages = () => Object.keys(learnt).filter((p) => !p.endsWith("*"));
