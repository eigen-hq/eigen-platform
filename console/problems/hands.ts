// The hands and eyes of a test person: a small server beside the browser. It
// shows what a person sees (a picture, and the words on what can be pressed)
// and does what a person can do. It gives away nothing a person would not
// see: no code, no names for screen readers, no address inside the cell. The
// person speaks German, and so does this.
import { createServer } from "node:http";
import { chmodSync, mkdirSync, writeFileSync } from "node:fs";
import type { AddressInfo } from "node:net";
import { setTimeout as wait } from "node:timers/promises";
import type { BrowserContext, Download, FileChooser, Page } from "@playwright/test";
import type { Mail } from "../stories/people.ts";
import type { Step } from "./problem.ts";

/** After so many steps a person has long given up. */
const patience = 25;

type Thing = { kind: string; words: string; x: number; y: number; options?: string[] };

/** What a person sees to press or fill in within the window, in reading order. Runs in the page. */
function things(): { all: Thing[]; above: boolean; below: boolean } {
  const press = "a[href],button,summary,label,[role=button],[role=link],[role=option],[role=tab],[role=menuitem],[role=menuitemradio],[role=menuitemcheckbox],[role=checkbox],[role=radio],[role=switch],[role=treeitem],[tabindex='0']";
  const fill = "input:not([type=hidden]),textarea,select,[contenteditable=true],[role=combobox],[role=textbox]";
  const all: Thing[] = [], seen = new Set<Element>();
  // Words only a screen reader reads are cut to a dot: nobody sees them.
  const unseen = [...document.querySelectorAll<HTMLElement>("body *")].filter((e) => e.offsetWidth <= 1 && e.offsetHeight <= 1 && e.innerText?.trim() && getComputedStyle(e).position === "absolute");
  const text = (e: Element) => {
    let said = (e as HTMLElement).innerText ?? e.textContent ?? "";
    for (const u of unseen) if (e.contains(u) && u !== e) said = said.replace(u.innerText, "");
    return said.replace(/\s+/g, " ").trim();
  };
  for (const e of document.querySelectorAll<HTMLElement>(`${press},${fill}`)) {
    const r = e.getBoundingClientRect(), x = r.x + r.width / 2, y = r.y + r.height / 2;
    if (r.width < 4 || r.height < 4 || x < 0 || y < 0 || x > innerWidth || y > innerHeight || !e.checkVisibility({ opacityProperty: true, visibilityProperty: true })) continue;
    const top = document.elementFromPoint(x, y);
    if (!top || !(e.contains(top) || top.contains(e))) continue;
    const field = e.matches(fill);
    // One thing is said once: a button within a link, a label around its field.
    if (!field && [...seen].some((s) => s.contains(e) && !s.matches(fill) && text(s) === text(e))) continue;
    if (e.matches("label") && e.querySelector(fill)) continue;
    seen.add(e);
    if (field) {
      const f = e as HTMLInputElement, label = [...(f.labels ?? [])].map(text).join(" ") || (e.getAttribute("aria-labelledby") ?? "").split(" ").map((id) => (id && document.getElementById(id) ? text(document.getElementById(id)!) : "")).join(" ").trim();
      const kind = f.type === "checkbox" ? (f.checked ? "Häkchen, gesetzt" : "Häkchen, leer") : f.type === "radio" ? (f.checked ? "Auswahl, gewählt" : "Auswahl") : f.tagName === "SELECT" ? "Liste" : "Feld";
      const holds = f.tagName === "SELECT" ? text((f as unknown as HTMLSelectElement).selectedOptions[0] ?? f) : f.type === "password" ? "•".repeat(f.value.length) : (f.value ?? text(e));
      const words = [label, holds ? `steht: ${holds}` : f.placeholder ? `blass: ${f.placeholder}` : ""].filter(Boolean).join(" | ");
      all.push({ kind, words, x, y, options: f.tagName === "SELECT" ? [...(f as unknown as HTMLSelectElement).options].map((o) => o.text.trim()) : undefined });
    } else {
      const on = e.getAttribute("aria-pressed") === "true" || e.getAttribute("aria-selected") === "true" || e.getAttribute("aria-checked") === "true";
      all.push({ kind: on ? "gewählt" : "", words: text(e).slice(0, 160), x, y });
    }
  }
  const scrolls = [document.scrollingElement!, ...document.querySelectorAll<HTMLElement>("main,[role=dialog],[role=dialog] *,main *")].filter((s) => {
    if (s === document.scrollingElement) return true;
    return s.scrollHeight > s.clientHeight + 24 && s.clientHeight > 200 && /auto|scroll/.test(getComputedStyle(s).overflowY);
  });
  return { all, above: scrolls.some((s) => s.scrollTop > 8), below: scrolls.some((s) => s.scrollTop + s.clientHeight < s.scrollHeight - 24) };
}

const help = `So handelst du. Hinter -- steht immer kurz, warum du das tust (was du dir davon erwartest).
  ./tu ansehen                         zeigt den Bildschirm noch einmal
  ./tu druecken 3 -- "warum"           drückt auf Nummer 3 der Liste
  ./tu druecken 640 320 -- "warum"     drückt auf eine Stelle im Bild (für Dinge, die nicht in der Liste stehen)
  ./tu tippen 5 "Text" -- "warum"      schreibt in das Feld Nummer 5
  ./tu waehlen 5 "Eintrag" -- "warum"  wählt in der Liste Nummer 5
  ./tu taste Enter -- "warum"          drückt eine Taste (Enter, Escape)
  ./tu runter / ./tu hoch              schiebt die Seite weiter
  ./tu zurueck -- "warum"              geht eine Seite zurück
  ./tu schliessen -- "warum"           schließt dieses Fenster, das vorige ist wieder da (wenn ein neues aufgegangen ist)
  ./tu anfang -- "warum"               geht zur Seite, auf der du begonnen hast
  ./tu post -- "warum"                 öffnet dein Mail-Postfach (das ist bei einem anderen Anbieter)
  ./tu code -- "warum"                 sieht auf deinem Handy in der App mit den sechsstelligen Codes nach
  ./tu datei "Name" -- "warum"         gibt eine deiner Dateien, wenn danach gefragt wird
  ./tu warten                          wartet zehn Sekunden
  ./tu unklar "Wort"                   merkt ein Wort oder einen Satz auf dem Bildschirm an, den du nicht verstehst (kostet nichts)
  ./tu fertig "was herauskam"          du bist fertig: sag in deinen Worten, was herausgekommen ist
  ./tu aufgeben "warum"                du gibst auf`;

export type Session = { steps: Step[]; answer: string; page: Page; loaded: string[] };

export type Wants = {
  page: Page;
  dir: string;
  home: string;
  phone: boolean;
  mails: () => Promise<Mail[]>;
  /** The six digits their phone shows. */
  code: () => Promise<string>;
  files: Record<string, string>;
  /** Waits until the AI in the product has said what it has to say. */
  thinking: () => Promise<void>;
};

/** Lets a test person at the browser until they end; begun gets what they need to begin. */
export async function hand({ page: first, dir, home, phone, mails, code, files, thinking }: Wants, begun: () => void): Promise<Session> {
  mkdirSync(dir, { recursive: true });
  const steps: Step[] = [], loaded: string[] = [], context: BrowserContext = first.context();
  let page = first, seen: Thing[] = [], news: string[] = [], asksFile: FileChooser | undefined, end: (s: Session) => void, over = false;
  const ended = new Promise<Session>((r) => (end = r));
  const watch = (p: Page) => {
    p.on("filechooser", (c) => ((asksFile = c), news.push(`Du wirst nach einer Datei gefragt. Du hast: ${Object.keys(files).join(", ") || "keine passende"}. (./tu datei "Name")`)));
    p.on("download", (d: Download) => (loaded.push(d.suggestedFilename()), news.push(`Eine Datei wurde auf dein Gerät geladen: ${d.suggestedFilename()}`)));
    p.on("dialog", (d) => (news.push(`Der Browser fragte: ${d.message()} – du hast OK gedrückt.`), void d.accept()));
    p.on("close", () => (page = context.pages().at(-1) ?? page));
  };
  watch(page);
  context.on("page", (p) => (watch(p), (page = p), news.push("Es ging ein neues Fenster auf.")));

  const settle = async () => {
    await page.waitForLoadState("domcontentloaded").catch(() => {});
    await wait(400);
    await thinking();
    // A person waits while something turns, and not for ever.
    await page.waitForFunction(() => !document.querySelector("[aria-busy=true],[data-waiting]"), null, { timeout: 8000 }).catch(() => {});
    await page.waitForLoadState("networkidle", { timeout: 1500 }).catch(() => {});
  };
  const look = async (name: string) => {
    const picture = `${name}.png`;
    await page.screenshot({ path: `${dir}/${picture}`, scale: "css", animations: "disabled" }).catch(() => {});
    const { all, above, below } = await page.evaluate(things).catch(() => ({ all: [] as Thing[], above: false, below: false }));
    seen = all;
    const list = all.map((t, i) => {
      const what = [t.kind, t.words ? `„${t.words}“` : `(ohne Worte, bei ${Math.round(t.x)} ${Math.round(t.y)})`].filter(Boolean).join(" ");
      return `  ${i + 1} ${what}${t.options ? `  Einträge: ${t.options.slice(0, 30).join(" / ")}` : ""}`;
    });
    const said = news.splice(0);
    return { picture, text: [`Bild: ${dir}/${picture}  (sieh es dir an)`, ...said.map((s) => `! ${s}`), "Zum Drücken oder Ausfüllen:", ...list, above ? "Weiter oben ist noch mehr." : "", below ? "Weiter unten ist noch mehr." : ""].filter(Boolean).join("\n") };
  };
  const tap = async (x: number, y: number) => {
    // A number or an address hands over to the device, which a browser without one waits for for ever.
    const other = await page.evaluate(([x, y]) => document.elementFromPoint(x!, y!)?.closest<HTMLAnchorElement>("a[href^='tel:'],a[href^='mailto:']")?.href, [x, y]).catch(() => undefined);
    if (other) return void news.push(`Dein Gerät öffnet dafür ${other.startsWith("tel:") ? "das Telefon" : "dein Mailprogramm"}: ${decodeURIComponent(other)}`);
    return void (phone ? await page.touchscreen.tap(x, y) : await page.mouse.click(x, y));
  };

  /** Does one thing and says what stood there; undefined for something nobody can do. */
  const act = async (verb: string, args: string[]): Promise<{ did: string; what: string } | string> => {
    const thing = seen[Number(args[0]) - 1];
    switch (verb) {
      case "druecken":
        if (args.length > 1) {
          const [x, y] = [Number(args[0]), Number(args[1])];
          const what = await page.evaluate(([x, y]) => ((document.elementFromPoint(x!, y!) as HTMLElement | null)?.innerText ?? "").slice(0, 80), [x, y]);
          await tap(x, y);
          return { did: "press", what: what || `Stelle ${x} ${y}` };
        }
        if (!thing) return `Nummer ${args[0]} gibt es nicht.`;
        await tap(thing.x, thing.y);
        return { did: "press", what: thing.words || `ohne Worte bei ${Math.round(thing.x)} ${Math.round(thing.y)}` };
      case "tippen": {
        if (!thing || args[1] === undefined) return "Sag Nummer und Text.";
        await tap(thing.x, thing.y);
        await page.keyboard.press("ControlOrMeta+A");
        // The browser's field for a day or a time has parts of its own, and the press lands in one of them. A person
        // sees that and puts it right: so what they wrote goes in whole.
        const kind = await page.evaluate(() => (document.activeElement as HTMLInputElement | null)?.type ?? "");
        const said = args[1].replace(/\b(\d{4})-(\d{2})-(\d{2})\b/, "$3.$2.$1").replace(/^(\d{2})(\d{2})(\d{4})$/, "$1.$2.$3"); // 23.12.2026, 2026-12-23 or 23122026
        const day = /(\d{1,2})\.\s*(\d{1,2})\.\s*(\d{4})/.exec(said), time = /(\d{1,2}):(\d{2})/.exec(args[1]);
        const parts = [kind.startsWith("date") && day && `${day[3]}-${day[2]!.padStart(2, "0")}-${day[1]!.padStart(2, "0")}`, /time/.test(kind) && time && `${time[1]!.padStart(2, "0")}:${time[2]}`].filter(Boolean);
        if (parts.length === (kind === "datetime-local" ? 2 : 1)) await page.locator(":focus").fill(parts.join("T")).catch(() => page.keyboard.type(args[1]!, { delay: 5 }));
        else await page.keyboard.type(args[1], { delay: 5 });
        return { did: "type", what: `${args[1]}  → ${thing.words}` };
      }
      case "waehlen": {
        if (!thing?.options || !args[1]) return "Das ist keine Liste zum Wählen.";
        const at = await page.evaluateHandle(([x, y]) => document.elementsFromPoint(x!, y!).find((e) => e.tagName === "SELECT") ?? null, [thing.x, thing.y]);
        const list = at.asElement();
        if (!list || !thing.options.includes(args[1])) return `Diesen Eintrag gibt es nicht: ${args[1]}`;
        await list.selectOption({ label: args[1] });
        return { did: "choose", what: args[1] };
      }
      case "taste":
        if (!["Enter", "Escape", "Tab", "ArrowDown", "ArrowUp", "Backspace"].includes(args[0] ?? "")) return "Diese Taste geht nicht.";
        await page.keyboard.press(args[0]!);
        return { did: "key", what: args[0]! };
      case "runter":
      case "hoch": {
        const { width, height } = page.viewportSize()!;
        await page.mouse.move(width / 2, height / 2);
        await page.mouse.wheel(0, (verb === "runter" ? 0.75 : -0.75) * height);
        return { did: "scroll", what: verb };
      }
      case "zurueck":
        if ((await page.evaluate(() => history.length).catch(() => 1)) <= 1 && context.pages().length > 1) await page.close();
        else await page.goBack({ timeout: 10_000 }).catch(() => {});
        return { did: "back", what: "zurück" };
      case "schliessen":
        // The other site is done with, and the window it was opened from stands there again. That is no turning round.
        if (context.pages().length < 2) return "Es ist nur dieses Fenster offen.";
        await page.close();
        return { did: "close", what: "Fenster zu" };
      case "anfang":
        await page.goto(home);
        return { did: "home", what: "zum Anfang" };
      case "post": {
        const esc = (s: string) => s.replace(/&/g, "&amp;").replace(/</g, "&lt;");
        const body = (await mails()).toReversed().slice(0, 6).map((m) => `<article><h2>${esc(m.subject)}</h2><p>${esc(m.text).replace(/https?:\/\/\S+/g, (u) => `<a href="${u}">${u.slice(0, 60)}</a>`).replace(/\n/g, "<br>")}</p></article>`);
        const box = await context.newPage();
        await box.setContent(`<html lang="de"><title>Postfach</title><style>body{font:16px sans-serif;margin:24px;max-width:700px}article{border-top:1px solid #ccc}h2{font-size:17px}</style><h1>Mein Postfach</h1>${body.join("") || "<p>Keine Mails.</p>"}</html>`);
        news.length = 0;
        return { did: "mail", what: "Postfach" };
      }
      case "code":
        news.push(`Auf deinem Handy steht gerade: ${await code()}`);
        return { did: "code", what: "Code vom Handy" };
      case "datei":
        if (!asksFile) return "Gerade fragt niemand nach einer Datei.";
        if (!files[args[0] ?? ""]) return `Diese Datei hast du nicht. Du hast: ${Object.keys(files).join(", ")}`;
        await asksFile.setFiles(files[args[0]!]!);
        asksFile = undefined;
        return { did: "file", what: args[0]! };
      case "warten":
        await wait(10_000);
        return { did: "wait", what: "" };
      case "unklar":
        return { did: "unclear", what: args.join(" ") };
      case "fertig":
        return { did: "done", what: args.join(" ") };
      case "aufgeben":
        return { did: "giveup", what: args.join(" ") };
      default:
        return `Das geht nicht: ${verb}\n${help}`;
    }
  };

  const say = async (words: string[]): Promise<string> => {
    if (over) return "Es ist zu Ende. Mach nichts mehr.";
    const [verb = "", ...rest] = words, cut = rest.indexOf("--");
    const args = cut < 0 ? rest : rest.slice(0, cut), why = cut < 0 ? "" : rest.slice(cut + 1).join(" ");
    if (verb === "ansehen") return (await look(`${String(steps.length).padStart(2, "0")}-noch-einmal`)).text;
    const from = Date.now(), url = page.url();
    const done = await act(verb, args).catch((e: Error) => `Das ging nicht: ${e.message.split("\n")[0]}`);
    if (typeof done === "string") return done;
    const last = done.did === "done" || done.did === "giveup";
    if (!last && done.did !== "unclear") await settle();
    const took = Math.round((Date.now() - from) / 100) / 10;
    const n = steps.length + 1, now = await look(String(n).padStart(2, "0"));
    steps.push({ n, ...done, why, url: last || done.did === "unclear" ? url : page.url(), picture: now.picture, took });
    writeFileSync(`${dir}/steps.json`, JSON.stringify(steps, null, 1));
    const used = steps.filter((s) => !["unclear", "wait"].includes(s.did)).length;
    if (last || used >= patience) {
      over = true;
      setTimeout(() => end({ steps, answer: done.did === "done" ? done.what : "", page, loaded }), 100);
      return last ? "Danke, das war es." : "Deine Zeit ist um. Danke, das war es.";
    }
    return done.did === "unclear" ? "Notiert." : `${now.text}\nSchritt ${used} von ${patience}.`;
  };

  const server = createServer((req, res) => {
    let body = "";
    req.on("data", (d) => (body += d));
    req.on("end", () => {
      queue = queue.then(() => say(JSON.parse(body) as string[])).catch((e: Error) => `Das ging nicht: ${e.message}`).then((t) => (res.end(`${t}\n`), t));
    });
  });
  let queue: Promise<string> = Promise.resolve("");
  await new Promise<void>((r) => server.listen(0, "127.0.0.1", r));
  // The one tool a test person has.
  writeFileSync(`${dir}/tu`, `#!/usr/bin/env python3\nimport json,sys,urllib.request\nprint(urllib.request.build_opener(urllib.request.ProxyHandler({})).open("http://127.0.0.1:${(server.address() as AddressInfo).port}/", json.dumps(sys.argv[1:]).encode(), timeout=900).read().decode())\n`);
  chmodSync(`${dir}/tu`, 0o755);
  await settle();
  const start = await look("00");
  writeFileSync(`${dir}/anfang.txt`, `${help}\n\nDas siehst du jetzt:\n${start.text}\n`);
  begun();
  try {
    return await ended;
  } finally {
    server.close();
  }
}
