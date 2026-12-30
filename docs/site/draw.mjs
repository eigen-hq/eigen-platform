// The drawings of the setup pages: things as they are, seen from above at an
// angle as the console shows them, with the words around them as text, so that
// the reader's own domain and server stand in them and a phone can wrap them.
// A page asks for one with <!-- picture: name -->; what it shows stands in the
// page's text too.

const C = Math.cos(Math.PI / 6), S = 0.5;
const at = (x, y, z) => [(x - y) * C, (x + y) * S - z];
const pts = (list) => list.map(([x, y]) => `${x.toFixed(1)},${y.toFixed(1)}`).join(" ");
/** A rounded slab, lying: its top, and the side one sees below it. */
function slab({ x = 0, y = 0, z = 0, w, d, h, r = 6, top, side, edge }) {
  const ring = (lift) => {
    const p = [];
    for (const [cx, cy, a0] of [[x + w - r, y + r, -90], [x + w - r, y + d - r, 0], [x + r, y + d - r, 90], [x + r, y + r, 180]]) {
      for (let i = 0; i <= 6; i++) {
        const a = ((a0 + i * 15) * Math.PI) / 180;
        p.push(at(cx + r * Math.cos(a), cy + r * Math.sin(a), lift));
      }
    }
    return p;
  };
  const a = ring(z + h), b = ring(z);
  // The hull of both rings is the body; the top lies on it.
  const all = [...a, ...b].sort((p, q) => p[0] - q[0] || p[1] - q[1]);
  const cross = (o, p, q) => (p[0] - o[0]) * (q[1] - o[1]) - (p[1] - o[1]) * (q[0] - o[0]);
  const half = (l) => l.reduce((s, p) => { while (s.length > 1 && cross(s.at(-2), s.at(-1), p) <= 0) s.pop(); s.push(p); return s; }, []).slice(0, -1);
  const hull = [...half(all), ...half([...all].reverse())];
  return `<polygon points="${pts(hull)}" fill="${side}"/><polygon points="${pts(a)}" fill="${top}"${edge ? ` stroke="${edge}" stroke-width="1"` : ""}/>`;
}
let n = 0;
/** One drawing with its own gradients, cut to what it shows. */
function art(name, box, defs, body) {
  const id = `a${n++}`;
  const [x, y, w, h] = box;
  return `<svg class="${name}" viewBox="${x} ${y} ${w} ${h}" aria-hidden="true"><defs>${defs.replaceAll("ID", id)}</defs>${body.replaceAll("ID", id)}</svg>`;
}
const lin = (id, a, b, x2 = 1, y2 = 1) => `<linearGradient id="ID${id}" x1="0" y1="0" x2="${x2}" y2="${y2}"><stop stop-color="${a}"/><stop offset="1" stop-color="${b}"/></linearGradient>`;
const GLOW = `<filter id="IDg" x="-50%" y="-50%" width="200%" height="200%"><feGaussianBlur stdDeviation="14"/></filter>`;
const glow = (w, d, color) => `<polygon points="${pts([at(0, 0, -6), at(w, 0, -6), at(w, d, -6), at(0, d, -6)])}" fill="${color}" opacity=".55" filter="url(#IDg)"/>`;

const APPS = ["#fff", "#6d54c9", "#ff7a2f", "#0b7a4b", "#2f8df0", "#f2b63c", "#8a4fa8", "#e8505b", "#21b8a6"];
/** A server, with the company's apps standing on it. */
function server(apps = 9) {
  const w = 120, d = 120;
  let s = glow(w, d, "#1fd0a3") + slab({ w, d, h: 12, r: 14, top: "url(#IDt)", side: "url(#IDs)", edge: "#5fe3c4" });
  for (let i = 0; i < apps; i++) {
    const x = 12 + (i % 3) * 34, y = 12 + Math.floor(i / 3) * 34;
    s += slab({ x, y, z: 12, w: 28, d: 28, h: 9, r: 7, top: APPS[i], side: `color-mix(in srgb, ${APPS[i]} 55%, #000)` });
  }
  return art("i-server", [-118, -40, 236, 190], GLOW + lin("t", "#24272c", "#15171a") + lin("s", "#1ba88c", "#2f6fd6", 1, 0), s);
}
/** Copies of it in another place, one per night. */
function backup() {
  const w = 74, d = 74;
  let s = glow(w, d, "#3f7be8");
  for (let i = 0; i < 6; i++) s += slab({ z: i * 9, w, d, h: 7, r: 9, top: i === 5 ? "#46d08a" : "#2b5fb8", side: `color-mix(in srgb, #2fb7a0 ${i * 18}%, #5b6be0)` });
  return art("i-backup", [-80, -74, 160, 170], GLOW, s);
}
/** A letter, standing. */
function letter() {
  const s = glow(96, 66, "#2f8df0") + slab({ w: 96, d: 66, h: 7, r: 7, top: "#f2f5f8", side: "#8fa3ba" }) +
    `<polyline points="${pts([at(5, 61, 7), at(48, 26, 7), at(91, 61, 7)])}" fill="none" stroke="#7d93ad" stroke-width="2.5" stroke-linejoin="round" stroke-linecap="round" transform="translate(0 0)"/>`;
  return art("i-letter", [-72, -24, 170, 120], GLOW, s);
}

const pill = (text, extra = "") => `<code class="pill ${extra}">${text}</code>`;
const way = (cls = "") => `<span class="way ${cls}"></span>`;
const thing = (drawing, title, sub = "") => `<div class="thing">${drawing}<b>${title}</b>${sub && `<small>${sub}</small>`}</div>`;
const WORDS = {
  whole: { en: ["Your domain", "Your server", "every app, sign-in and mail", "Backups", "every night, in another place"], de: ["Deine Domain", "Dein Server", "alle Apps, Anmeldung und Mail", "Backups", "jede Nacht, an einem anderen Ort"] },
  star: { en: ["Every name of an app", "one record", "Your server"], de: ["Die Namen aller Apps", "ein Eintrag", "Dein Server"] },
  "reverse-dns": {
    en: ["DNS", "at your domain provider", "Reverse DNS", "at your server provider", "Name", "Address", "Both ways match: Gmail and Outlook accept your mail."],
    de: ["DNS", "beim Domain-Anbieter", "Reverse DNS", "beim Serveranbieter", "Name", "Adresse", "Hin und zurück passt: Gmail und Outlook nehmen deine Mail an."],
  },
  ports: { en: ["Pages and apps", "Calls", "Mail", "Everything else", "Firewall", "Your server"], de: ["Seiten und Apps", "Anrufe", "Mail", "Alles andere", "Firewall", "Dein Server"] },
};
const SCENES = {
  whole: (w, domain) => `<div class="row">${`<div class="thing"><div class="stack">${pill(domain, "big")}</div><b>${w[0]}</b></div>`}${way()}${thing(server(), w[1], w[2])}${way("slow")}${thing(backup(), w[3], w[4])}</div>`,
  star: (w, domain) => `<div class="row"><div class="thing"><div class="stack">${["console", "files", "chat"].map((a) => pill(`<i>${a}</i>.${domain}`)).join("")}</div><b>${w[0]}</b></div>${way("in")}<div class="thing"><div class="stack">${pill(`<i>*</i>.${domain}`, "big lit")}</div><b>${w[1]}</b></div>${way()}${thing(server(), w[2], "203.0.113.10")}</div>`,
  "reverse-dns": (w, domain) => `<div class="pair"><div class="thing">${letter()}<b>${w[4]}</b>${pill(`mail.${domain}`)}</div><div class="both"><p><b>${w[0]}</b><small>${w[1]}</small></p>${way()}${way("back")}<p class="lit"><b>${w[2]}</b><small>${w[3]}</small></p></div><div class="thing">${server()}<b>${w[5]}</b>${pill("203.0.113.10")}</div></div><p class="says">${w[6]}</p>`,
  ports: (w) => `<div class="gate"><ul><li><b>${w[0]}</b><span></span></li><li><b>${w[1]}</b><span></span></li><li><b>${w[2]}</b><span></span></li><li class="no"><b>${w[3]}</b><span></span></li></ul><div class="wall"><i>${w[4]}</i></div>${thing(server(), w[5])}</div>`,
};
export function draw(name, lang, domain) {
  if (!SCENES[name]) throw new Error(`no picture ${name}`);
  return `<figure class="scene s-${name} not-content">${SCENES[name](WORDS[name][lang], domain)}</figure>`;
}
