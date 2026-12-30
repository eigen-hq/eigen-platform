// What the accessibility tests look at (E-591): every page of the console,
// taken from its own table of places, so a new page is checked without a
// line here, and what opens over or inside them.
import { readFileSync } from "node:fs";
import type { Locator, Page } from "@playwright/test";
import type { Place as Seen } from "@cell/ui/a11y";
import { AREAS, SETTINGS, START_TABS, type Place as Nav } from "../src/shell/nav";

export type Place = Seen & {
  /** What a person presses to open it; left out, the page itself is looked at. */
  opener?: (page: Page) => Locator;
  /** What is looked at once it is open. */
  scope?: string;
  /** Only where it exists. */
  only?: "desktop" | "phone";
  /** What the made-up cell is told first, by a cookie. */
  cookie?: { name: string; value: string };
};

const nav: Nav[] = [...START_TABS, ...AREAS.flatMap((a) => (typeof a === "string" ? [] : a.tabs.length ? a.tabs : [a])), SETTINGS];
const DIALOG = "[role=dialog]";
/** The language whose pages are looked at (docs/testing.md). */
export const LANG = process.env.CELL_LANG ?? "en";
/** A button by its name; de is what the German page calls it, left out where it says the same. */
const button = (en: RegExp, de = en) => (page: Page) => page.getByRole("button", { name: LANG === "de" ? de : en }).first();

/** What a visitor sees whom the ingress refuses (deploy/base/ingress-address.yaml). */
const refused = () => {
  const html = /^ {2}ban\.html: \|\n((?: {4}.*\n|\n)+)/m.exec(readFileSync(new URL("../../deploy/base/ingress-address.yaml", import.meta.url), "utf8"))?.[1];
  if (!html) throw new Error("ban.html is no longer in deploy/base/ingress-address.yaml: tell a11y/places.ts where it is");
  return html.replace(/^ {4}/gm, "");
};

const PAGES: Place[] = [
  ...nav.map((p) => ({ name: p.href === "/" ? "Start" : p.label, path: p.href })),
  { name: "Everything", path: "/all", only: "phone" },
  { name: "Jobs", path: "/jobs" },
  { name: "Installs", path: "/deploys" },
  { name: "Own apps", path: "/own" },
  { name: "Move the company", path: "/move" },
  { name: "Assistant", path: "/assistant" },
  { name: "Guide", path: "/guide" },
  { name: "Guide, a page", path: "/guide/start" },
  { name: "An app", path: "/apps/nextcloud" },
  { name: "A change", path: "/changes/nextcloud-command-q8w2" },
  { name: "A task", path: "/agents/ask-paperless-backups-r2kd" },
  // A plan whose call an admin may let run by itself (E-608).
  { name: "A plan with a call", path: "/agents/ask-nextcloud-enable-w2rk" },
  { name: "A plan with a mail that goes out", path: "/agents/ask-invoice-linde-w5tc" },
  { name: "An install", path: "/deploys/tally-q8n2" },
  // The first setup (E-680), scene by scene.
  { name: "Setup", path: "/setup" },
  { name: "Setup, who is first", path: "/welcome#link" },
  { name: "Setup, a link that is over", path: "/welcome#over" },
  { name: "An invitation", path: "/invite#link" },
  { name: "An invitation that is over", path: "/invite#over" },
  { name: "Setup, the logins", path: "/setup#mail" },
  { name: "Setup, the people", path: "/setup#people" },
];

export const OPENED: Place[] = [
  { name: "Start, a tile opened", path: "/", opener: button(/^Backups\b/), scope: DIALOG },
  // On a phone what opens from below (E-1613).
  { name: "A row opened", path: "/storage", opener: button(/^Clean up/, /^Aufräumen/), scope: DIALOG, only: "phone" },
  { name: "Start, all that waits", path: "/", opener: button(/^See all \d+/, /^Alle \d+ ansehen/), scope: DIALOG },
  { name: "Search", path: "/", opener: button(/^Search$/, /^Suchen$/), scope: DIALOG },
  { name: "Talking to the agent", path: "/", opener: (p) => p.locator(".dock button[aria-expanded]"), scope: DIALOG },
  { name: "Appearance", path: "/me", opener: button(/^Appearance/, /^Aussehen/), scope: DIALOG },
  { name: "Team, a person", path: "/team", opener: button(/Anna Weber/), scope: DIALOG },
  { name: "Team, an invitation", path: "/team", opener: button(/^Invite someone$/, /^Jemanden einladen$/), scope: DIALOG },
  { name: "Team, someone from outside", path: "/team", opener: button(/Carla Neumann/), scope: DIALOG, only: "desktop" },
  { name: "Team, letting someone in", path: "/team", opener: button(/from outside$/, /von außen einladen/), scope: DIALOG },
  // Before a step that does lasting harm (E-1142).
  { name: "Signing in once more", path: "/team", cookie: { name: "mock-who", value: "old" }, opener: button(/^Install it$/, /^Installieren$/), scope: DIALOG },
  { name: "Backups, all settings", path: "/backups", opener: button(/Every backup and setting/, /Alle Backups und Einstellungen/), scope: DIALOG },
  { name: "Machines, adding one", path: "/machines", opener: button(/Add a machine/, /Server hinzufügen/), scope: DIALOG },
  { name: "Devices, one computer", path: "/devices", opener: button(/Jonas Keller/), scope: DIALOG },
  { name: "Setup, the plan", path: "/setup#company", opener: button(/^Show me my cell/, /^Zeig mir, was passt/), scope: "main" },
  { name: "Devices, adding one", path: "/devices", opener: button(/^Add a computer/, /^Computer hinzufügen/), scope: DIALOG },
  { name: "Devices, adding an app", path: "/devices", opener: button(/^Add an app/, /^App hinzufügen/), scope: DIALOG, only: "desktop" },
];

// The headlines of a page that did not open.
const failed = /^(Nothing lives here|This page is for|I could not open|Hier ist nichts|Diese Seite ist für|Ich konnte .* nicht öffnen)/;
export const PLACES: Place[] = [...PAGES, ...OPENED, { name: "Refused visitor", path: "/refused", html: refused() }].map((p) => ({ ...p, ready: "main h1:not([aria-busy=true])", failed }));
