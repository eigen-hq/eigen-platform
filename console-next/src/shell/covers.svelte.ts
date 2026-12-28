// The picture over a page's head: the page's own (places.ts, covers/pages.ts), one
// of the motifs, or one from the person's files. Ours come in the light of the
// hour. What they pick is kept in the browser, as how the console looks is
// (look.svelte.ts): the choice in localStorage, a file of theirs in its cache.
import { MOTIFS } from "./motifs";
import { GROUPS } from "./places";

/** The picture each place has of its own, by its address. */
const OWN: Record<string, string> = {
  "/": "stream",
  "/apps": "tiles",
  "/catalog": "kinds",
  "/organization": "circles",
  "/mail": "arcs",
  "/knowledge": "stars",
  "/agents": "attention",
  "/ai": "flow",
  "/machines": "towers",
  "/backups": "layers",
  "/security": "print",
  "/records": "ink",
  "/you": "stream",
};
/** What is kept for a file of their own, in place of a motif's name. */
const FILE = "file";
/** Wide enough for a wide window at twice its pixels; of a tall picture only the middle is kept. */
const WIDE = 2400, TALLEST = 1.5;
/** A head is about ten times as wide as high. */
const BAND = 10;

/** One of ours by its name, or theirs by its address; `ink` is what one reads on theirs. */
export type Cover = { name: string } | { url: string; ink: "light" | "dark" };

const partNow = () => {
  const hour = new Date().getHours();
  return hour >= 21 || hour < 5 ? "night" : hour < 8 ? "dawn" : hour < 11 ? "morning" : hour < 14 ? "noon" : hour < 17 ? "afternoon" : "evening";
};
let part = $state(partNow());
setInterval(() => (part = partNow()), 60_000);

/** The file of one of our pictures at this hour. */
export const coverFile = (name: string, look: "light" | "dark", small = false) => `/covers/${small ? "small/" : ""}${name}-${part}-${look}.avif`;
/** Its files, in the light and in the dark; of theirs there is one. */
export const coverUrls = (c: Cover) => ("name" in c ? [coverFile(c.name, "light"), coverFile(c.name, "dark")] : [c.url]);

const key = (place: string) => `cover:${place}`;
const files = () => caches.open("covers");
const fileAt = (place: string) => `/own-cover${place}`;
/** Each place, and one's own profile. */
const places = [...GROUPS.flatMap((g) => g.places.map((p) => p.href)), "/you"];

const picked = $state<Record<string, string | null>>(Object.fromEntries(places.map((p) => [p, localStorage.getItem(key(p))])));
const theirs = $state<Record<string, { url: string; ink: "light" | "dark" } | undefined>>({});
let tried = $state.raw<{ place: string; name: string }>();

async function readFile(place: string) {
  try {
    const kept = await (await files()).match(fileAt(place));
    if (!kept) return;
    const before = theirs[place];
    theirs[place] = { url: URL.createObjectURL(await kept.blob()), ink: kept.headers.get("X-Ink") === "light" ? "light" : "dark" };
    // The head still shows it until the next one is there.
    if (before) setTimeout(() => URL.revokeObjectURL(before.url), 5000);
  } catch (e) {
    console.error("The picture of a page was not read", e);
  }
}
for (const p of places) if (picked[p]?.startsWith(FILE)) void readFile(p);
// Picked in another tab of the browser.
addEventListener("storage", (e) => {
  const place = places.find((p) => key(p) === e.key);
  if (!place) return;
  picked[place] = e.newValue;
  if (e.newValue?.startsWith(FILE)) void readFile(place);
});

/** The picture over a place: the one looked at in the menu, else the picked one, else its own. */
export function coverOf(place: string): Cover {
  if (tried?.place === place) return { name: tried.name };
  const now = picked[place];
  if (now?.startsWith(FILE) && theirs[place]) return theirs[place];
  return { name: MOTIFS.find((m) => m.name === now)?.name ?? ownOf(place) };
}
export const ownOf = (place: string) => OWN[place] ?? "stream";
/** What is picked for it, "" for its own. */
export const pickedOf = (place: string) => (picked[place]?.startsWith(FILE) ? FILE : MOTIFS.find((m) => m.name === picked[place])?.name) ?? "";
/** Shows one over the head while the menu is on it. */
export const tryOn = (place: string, name?: string) => (tried = name ? { place, name } : undefined);

function keep(place: string, now: string | null) {
  picked[place] = now;
  if (now) localStorage.setItem(key(place), now);
  else localStorage.removeItem(key(place));
}
/** A motif by its name, or "" for the page's own picture. */
export function pick(place: string, name: string) {
  keep(place, name || null);
  void files().then((f) => f.delete(fileAt(place)));
}

/** A file of theirs, drawn anew: nothing else of it is kept, such as where a photo was taken. Fails when it is no picture this browser reads. */
export async function pickFile(place: string, file: File) {
  const from = URL.createObjectURL(file);
  try {
    const image = new Image();
    image.src = from;
    await image.decode();
    const high = Math.min(image.naturalHeight, Math.round(image.naturalWidth * TALLEST));
    const scale = Math.min(1, WIDE / image.naturalWidth);
    const canvas = document.createElement("canvas");
    canvas.width = Math.round(image.naturalWidth * scale);
    canvas.height = Math.round(high * scale);
    const c = canvas.getContext("2d")!;
    // What is see-through in it would turn black.
    c.fillStyle = "#fff";
    c.fillRect(0, 0, canvas.width, canvas.height);
    c.imageSmoothingQuality = "high";
    c.drawImage(image, 0, (image.naturalHeight - high) / 2, image.naturalWidth, high, 0, 0, canvas.width, canvas.height);
    const drawn = await new Promise<Blob>((yes, no) => canvas.toBlob((b) => (b ? yes(b) : no(new Error("The picture was not drawn"))), "image/jpeg", 0.85));
    await (await files()).put(fileAt(place), new Response(drawn, { headers: { "Content-Type": "image/jpeg", "X-Ink": inkOn(c, canvas.width, canvas.height) } }));
    await readFile(place);
    // Another one each time, so the other tabs hear of a second file too.
    keep(place, `${FILE}:${Date.now()}`);
  } finally {
    URL.revokeObjectURL(from);
  }
}

/** Which words read better on the part of it the head shows: light ones on a dark picture. */
function inkOn(c: CanvasRenderingContext2D, width: number, height: number) {
  const band = Math.max(1, Math.min(height, Math.round(width / BAND)));
  const { data } = c.getImageData(0, Math.floor((height - band) / 2), width, band);
  const linear = (v: number) => (v / 255 <= 0.04045 ? v / 255 / 12.92 : ((v / 255 + 0.055) / 1.055) ** 2.4);
  let sum = 0, n = 0;
  for (let i = 0; i < data.length; i += 64, n++) sum += 0.2126 * linear(data[i]!) + 0.7152 * linear(data[i + 1]!) + 0.0722 * linear(data[i + 2]!);
  // Where black and white read alike well (WCAG).
  return sum / n < 0.179 ? "light" : "dark";
}

/** The pictures of all places, asked for once nothing else is: a page then comes with its own at once. */
export function coversAhead() {
  const look = document.documentElement.classList.contains("dark") ? "dark" : "light";
  const ahead = () =>
    places.map((p) => {
      const cover = coverOf(p), image = new Image();
      if ("name" in cover) image.src = coverFile(cover.name, look);
      return image;
    });
  let held: HTMLImageElement[] = [];
  const later = setTimeout(() => (held = ahead()), 1000);
  return () => {
    clearTimeout(later);
    held.length = 0;
  };
}
