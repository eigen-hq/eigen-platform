// The protocol of one run: whoever reads it can follow the level step by step.
import type { Counted, Step } from "./problem.ts";

export type Result = Counted & {
  id: string; run: number; says: string; who: string; device: string; start: string; target: number; criterion: string; way: number;
  solved: true | string; itself: boolean; level: number; because: string; answer: string; seconds: number; modelTurns: number;
};

const esc = (s: unknown) => String(s).replace(/&/g, "&amp;").replace(/</g, "&lt;");
const verbs: Record<string, string> = { press: "drückt", type: "schreibt", choose: "wählt", file: "gibt die Datei", key: "drückt die Taste", scroll: "schiebt", back: "geht zurück", home: "geht zum Anfang", mail: "öffnet das Postfach", wait: "wartet", unclear: "versteht nicht", done: "ist fertig", giveup: "gibt auf" };
const levels = ["nicht gelöst", "mühsam", "leicht", "vorbereitet", "erledigt"];

export const protocol = (r: Result, steps: Step[]) => `<!doctype html><html lang="de"><meta charset="utf-8"><title>${r.id} Lauf ${r.run}</title>
<style>body{font:16px/1.5 system-ui;margin:32px auto;max-width:1100px;padding:0 16px}dl{display:grid;grid-template-columns:max-content 1fr;gap:4px 16px}dt{color:#666}dd{margin:0}
li{display:grid;grid-template-columns:minmax(0,1fr) minmax(0,1fr);gap:24px;border-top:1px solid #ddd;padding:16px 0}ol{padding:0;list-style:none}img{width:100%;max-height:560px;object-fit:contain;object-position:left top;border:1px solid #ddd}.why{color:#555}.turn{background:#fff4e5}</style>
<h1>${r.id} ${esc(r.says)}</h1>
<p><b>Stufe ${r.level}, ${levels[r.level]}.</b> Ziel ist ${r.target}, ${levels[r.target]}. Grund: ${esc(r.because)}.</p>
<dl><dt>Gelöst heißt</dt><dd>${esc(r.criterion)}</dd><dt>Prüfung an der Zelle</dt><dd>${r.solved === true ? "gelöst" : esc(r.solved || "nicht gelöst")}${r.itself ? ", vom Produkt selbst" : ""}</dd>
<dt>Sagt die Testperson</dt><dd>${esc(r.answer || "nichts")}</dd><dt>Erster Klick</dt><dd>${r.firstRight ? "richtig" : "falsch"}</dd>
<dt>Schritte</dt><dd>${r.presses} mal gedrückt, ${r.entries} mal geschrieben; der kürzeste Weg braucht ${r.way}</dd><dt>Umgekehrt</dt><dd>${r.back} mal</dd>
<dt>Unklare Wörter</dt><dd>${esc(r.unclear.join(", ") || "keine")}</dd><dt>KI im Produkt</dt><dd>${r.modelTurns ? "Ersatz, kein echtes Modell" : "nicht gefragt"}</dd><dt>Dauer</dt><dd>${r.seconds} s</dd></dl>
<ol><li><p>So beginnt es.</p><img src="00.png" alt=""></li>
${steps.map((s) => `<li${["back", "home", "unclear"].includes(s.did) ? ' class="turn"' : ""}><div><p><b>${s.n}. ${verbs[s.did] ?? s.did}</b> ${esc(s.what)}</p><p class="why">${esc(s.why)}</p><p class="why">${esc(s.url)}, ${s.took} s</p></div><img src="${s.picture}" alt=""></li>`).join("\n")}</ol></html>
`;
