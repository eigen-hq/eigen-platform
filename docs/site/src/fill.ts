/** What the pages have as examples, longest first. */
const DOMAINS = ["cell.example.com", "cloud.example.com"];
const ADDRESS = "203.0.113.10";
const STAR = /\*\.(?:cell|cloud)(?![\w.-]*\w)/g;
const KEYS = { domain: "docs-domain", address: "docs-address" } as const;
export type Own = { domain: string; address: string };

const okDomain = (s: string) => /^([a-z0-9]([a-z0-9-]*[a-z0-9])?\.)+[a-z]{2,}$/.test(s);
const okAddress = (s: string) => /^(\d{1,3}\.){3}\d{1,3}$/.test(s) && s.split(".").every((n) => +n < 256);

/** What somebody typed, as the pages need it; empty while it is none. */
export function clean(kind: keyof Own, typed: string): string {
  const s = typed.trim().toLowerCase().replace(/^https?:\/\//, "").replace(/[/:].*$/, "").replace(/^\*\./, "");
  return (kind === "domain" ? okDomain(s) : okAddress(s)) ? s : "";
}
export function own(): Own {
  try {
    return { domain: clean("domain", localStorage.getItem(KEYS.domain) ?? ""), address: clean("address", localStorage.getItem(KEYS.address) ?? "") };
  } catch {
    return { domain: "", address: "" };
  }
}
export function keep(kind: keyof Own, value: string) {
  try {
    localStorage.setItem(KEYS[kind], value);
  } catch {
    // A browser that keeps nothing: it holds for this page.
  }
}
/** The star as a form wants it that adds the domain by itself: `*.cell`, or `*` for a whole domain. */
function star(domain: string): string {
  const parts = domain.split(".");
  // co.uk and the like: the name one buys has three parts.
  const own = parts.length > 2 && parts.at(-1)!.length === 2 && /^(co|com|net|org|ac|gov|or|ne)$/.test(parts.at(-2)!) ? 3 : 2;
  return ["*", ...parts.slice(0, -own)].join(".");
}
export function filled(text: string, is: Own): string {
  if (is.domain) text = text.replace(STAR, star(is.domain));
  if (is.domain) for (const d of DOMAINS) text = text.replaceAll(d, is.domain);
  if (is.address) text = text.replaceAll(ADDRESS, is.address);
  return text;
}

const texts = new Map<Text, string>();
const copies = new Map<HTMLElement, string>();
/** Puts the reader's own values into the page; the examples come back when they are gone. */
export function fill(is: Own = own()) {
  const page = document.querySelector("main");
  if (!page) return;
  if (!texts.size) {
    const walk = document.createTreeWalker(page, NodeFilter.SHOW_TEXT);
    for (let n = walk.nextNode() as Text | null; n; n = walk.nextNode() as Text | null) {
      if ([...DOMAINS, ADDRESS].some((e) => n!.data.includes(e)) || n.data.search(STAR) >= 0) texts.set(n, n.data);
    }
    for (const b of page.querySelectorAll<HTMLElement>("[data-code]")) copies.set(b, b.dataset.code!);
  }
  for (const [n, was] of texts) n.data = filled(was, is);
  for (const [b, was] of copies) b.dataset.code = filled(was, is);
}
