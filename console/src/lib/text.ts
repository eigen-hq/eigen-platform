// Answers of text endpoints (logs): openapi-fetch leaves out an empty body
// and parses a JSON error into an object, so both need a look.

/** The text of a successful answer, or an error with the API's own message. */
export function textOf(r: { data?: string; error?: unknown; response: { ok: boolean; status: number } }): string {
  if (r.response.ok) return r.data ?? "";
  let e = r.error;
  if (typeof e === "string") {
    try {
      e = JSON.parse(e);
    } catch {
      if (e) throw new Error(e as string);
    }
  }
  const msg = (e as { error?: unknown } | undefined)?.error;
  throw new Error(typeof msg === "string" && msg ? msg : `The API answered HTTP ${r.response.status}.`);
}

/** A label in the middle of a line: small in English, where German nouns keep their capital (i18n/de/lib/text.ts). */
export const inside = (label: string) => label.toLowerCase();

/** A machine's name without the prefix of the local tools that made it. */
export const machineName = (name: string) => name.replace(/^lima-|^k3d-/, "");

// Go's strings.TrimSpace: Unicode white space, which JavaScript's trim
// counts differently (U+0085 and U+FEFF). A scan from both ends, as a
// regular expression for the end takes quadratic time.
const space = /[\t\n\v\f\r \u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]/;
export function trimSpace(s: string) {
  let [i, j] = [0, s.length];
  while (i < j && space.test(s.charAt(i))) i++;
  while (j > i && space.test(s.charAt(j - 1))) j--;
  return s.slice(i, j);
}

/** A shared entry's body as the API stores it: NUL replaced, trimmed. */
export const storedBody = (s: string) => trimSpace(s.replaceAll("\0", "�"));

/** UTF-8 bytes, as the API counts them. */
export const bytes = (s: string) => new TextEncoder().encode(s).length;

/** A file's text, if it is UTF-8: read as UTF-8, a file in another encoding would load with its characters changed. */
export async function utf8(f: File) {
  const raw = await f.arrayBuffer();
  try {
    return new TextDecoder("utf-8", { fatal: true }).decode(raw);
  } catch {
    throw new Error(`${f.name} is no UTF-8 text: save it as UTF-8 and load it again.`);
  }
}

/** What a shared entry's form sends: the fields as the API stores them. */
export const asStored = <T extends { title: string; body: string; ref: string }>(f: T): T => ({ ...f, title: trimSpace(f.title), body: storedBody(f.body), ref: trimSpace(f.ref) });
/** A shared entry's link when the browser can open it: some links the API takes (an IPv6 zone) it cannot. */
export function opens(ref?: string) {
  if (!ref || !/^https?:\/\//i.test(ref)) return undefined;
  try {
    new URL(ref); // URL.canParse is newer than the browsers the console runs in
    return ref;
  } catch {
    return undefined;
  }
}

/** What an app wrote, in Markdown, for Prose: a heading is bold, a link its words, a picture gone. */
export const readable = (md: string) =>
  md
    .replace(/!\[[^\]]*\]\([^)]*\)/g, "")
    .replace(/\[([^\]]+)\]\((?:[^()\s]|\([^()\s]*\))*(?:\s+"[^"]*")?\)/g, "$1")
    .replace(/^#{1,6}\s+(.+?)\s*$/gm, "\n**$1**\n")
    .replace(/\\([\\`*_{}[\]()#+.!|<>~-])/g, "$1")
    .trim();

/** A Kubernetes quantity as people read it: 8Gi is 8 GB, 512Mi 512 MB. */
export const quantity = (q: string) => q.replace(/^([\d.]+)\s*([KMGTP])i$/, "$1 $2B");

/** A number with at most so many decimals, as the page's language writes it: 1.2. all keeps them: 1.0. */
export const decimal = (v: number, digits = 1, all = false) => v.toLocaleString("en", { maximumFractionDigits: digits, minimumFractionDigits: all ? digits : 0 });

/** A count with its noun: "1 app", "3 apps", "2 people". */
export const plural = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`;

/**
 * Where the first sentence of t ends that has at least `from` characters, by a sign of `ends` before a space.
 * One inside brackets, quotes or code is part of what is quoted ("raise SystemExit('e2e: no start')") and ends nothing.
 */
export function sentenceEnd(t: string, ends = ".!?", from = 1): number {
  let deep = 0, quoted = false, code = false;
  for (let i = 0; i < t.length; i++) {
    const c = t[i]!;
    if (c === "`") code = !code;
    else if (code) continue;
    else if (c === '"') quoted = !quoted;
    else if ("([{".includes(c)) deep++;
    else if (")]}".includes(c)) deep = Math.max(0, deep - 1);
    else if (ends.includes(c) && !deep && !quoted && i + 1 >= from && /^(\s|$)/.test(t.slice(i + 1, i + 2))) return i + 1;
  }
  return t.length;
}

/** Names in a row: "Nextcloud, Outline and 2 more". */
export const list = (names: string[]) => (names.length > 3 ? `${names.slice(0, 2).join(", ")} and ${names.length - 2} more` : names.length > 1 ? `${names.slice(0, -1).join(", ")} and ${names.at(-1)}` : (names[0] ?? ""));

/** What a person reads of a failure: the platform's sentences, without the evidence after "Details:". */
export const plainOf = (message?: string) => (message ?? "").split(" Details:")[0]!.trim();
/** A reason as a sentence: a capital first, a full stop last, the evidence after "Details:" kept as it is. */
export function sentenceOf(message?: string): string {
  const [said = "", raw] = (message ?? "").split(/ Details: (.*)$/s);
  const t = said.trim();
  return (t ? `${t[0]!.toUpperCase()}${t.slice(1)}${/[.!?]$/.test(t) ? "" : "."}` : "It gave no reason.") + (raw ? ` Details: ${raw}` : "");
}
/** A failure in our own words, with the cause right after what happened: that is what one reads and hears next.
 * What an outside server or an app answered stays apart after "Details:". Failure hands all of it to the agent as quoted data. */
export function quoted(said: string, message?: string) {
  if (!message?.trim()) return said;
  const [, what = said, then = ""] = /^(.*?[.?!])(?: (?=\p{Lu})(.*))?$/su.exec(said) ?? [], [cause = "", raw] = sentenceOf(message).split(/ Details: (.*)$/s);
  return [what, cause, then].filter(Boolean).join(" ") + (raw ? ` Details: ${raw}` : "");
}
