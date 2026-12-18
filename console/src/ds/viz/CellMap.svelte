<script lang="ts">
  // The map of the cell (E-552, the design's mapPage) as one SVG: the world
  // on top, the sign-in, the apps, the services they share. A tap on
  // anything lights what it is wired to, a second one opens its place.
  // What ran through a line in the last day moves on it, the busiest few
  // while the map is calm, all in "data flow", where a line is as thick as
  // what was measured; never with reduced motion. An app that is down
  // stands faded, its lines broken.
  import type { AppState } from "../AppIcon.svelte";
  import { icons, type IconName } from "../icons";
  import type { Mark } from "../../lib/logos";
  import { related, SH, SW, type CellMap, type Used } from "../../lib/cellmap";

  let { m, sel = "", flow = false, markOf, stateOf, onpick, onopen }: { m: CellMap; sel?: string; flow?: boolean; markOf: (app: string) => Mark | undefined; stateOf: (app: string) => AppState; onpick: (key: string) => void; onopen?: (key: string) => void } = $props();
  const reduce = matchMedia("(prefers-reduced-motion: reduce)").matches;
  // Under the pointer the map shows what a thing is wired to, as a tap does.
  let hov = $state("");
  const look = $derived(sel || hov);
  const lit = $derived(look ? related(m, look) : null);
  const ICON: Record<string, IconName> = { db: "db", files: "files", mail: "mail", ai: "ai", know: "know", tools: "tools", net: "globe", lan: "lan", prov: "prov", mx: "mx", bk: "bk", login: "login" };
  const tint = (app: string) => {
    const k = markOf(app);
    return k && "hex" in k ? `color-mix(in oklch, #${k.hex} calc(var(--appsat, 1) * 100%), var(--app-mono))` : "var(--app-mono)";
  };
  // A line in the app's color; a black, white or grey brand draws in the ink so it still shows.
  const line = (app: string) => {
    const k = markOf(app);
    if (!k || !("hex" in k)) return "";
    const [r, g, b] = [0, 2, 4].map((i) => parseInt(k.hex.slice(i, i + 2), 16) / 255);
    return Math.max(r!, g!, b!) - Math.min(r!, g!, b!) < 0.15 ? "" : tint(app);
  };
  const short = (s: string, n: number) => (s.length > n ? `${s.slice(0, n - 1)}…` : s);
  // Under a tile, what the app is for, as people say it; its name where two share a word.
  const label = $derived.by(() => {
    const n = new Map<string, number>();
    for (const a of m.apps) if (a.app.usedFor) n.set(a.app.usedFor, (n.get(a.app.usedFor) ?? 0) + 1);
    return (a: (typeof m.apps)[number]) => (a.app.usedFor && n.get(a.app.usedFor) === 1 ? a.app.usedFor : a.title);
  });

  // How thick a measured line is: against the biggest of its own unit.
  const top = $derived.by(() => {
    const t = new Map<string, number>();
    for (const u of [...m.measured.values(), ...m.links.flatMap((l) => (l.used ? [l.used] : []))]) t.set(u.unit, Math.max(t.get(u.unit) ?? 0, u.count));
    return t;
  });
  const width = (u?: Used) => (flow && u ? 1 + 3.2 * Math.sqrt(u.count / (top.get(u.unit) || 1)) : 0);

  const down = $derived(new Set(m.apps.filter((a) => ["need", "work"].includes(stateOf(a.name))).map((a) => a.name)));
  const cut = (l: Line) => !l.ext && l.cls !== "stub" && l.ends.some((e) => down.has(e));

  // idle: a line drawn only while one of its ends is looked at, so the map stays calm.
  type Line = { id: string; d: string; ends: string[]; stroke: string; w: number; ext?: boolean; used?: Used; cls?: string; idle?: boolean };
  const lines = $derived.by((): Line[] => {
    const out: Line[] = [];
    // Apps to the services they use, each port spread along the card's top.
    for (const s of m.services) {
      const us = m.apps.filter((a) => a.uses.includes(s.key));
      us.forEach((a, i) => {
        const px = s.x + 16 + (SW - 32) * (us.length > 1 ? i / (us.length - 1) : 0.5);
        const y1 = a.y + 44, y2 = m.sy - 2;
        const used = m.measured.get(`${a.name}|${s.key}`);
        out.push({ id: `${a.name}-${s.key}`, d: `M${a.x.toFixed(1)} ${y1} C${a.x.toFixed(1)} ${y1 + 70} ${px.toFixed(1)} ${y2 - 70} ${px.toFixed(1)} ${y2}`, ends: [a.name, s.key], stroke: line(a.name), w: width(used), used });
      });
    }
    // The sign-in: a short plug from each app behind it.
    for (const a of m.apps) if (a.signIn) out.push({ id: `${a.name}-login`, d: `M${a.x.toFixed(1)} ${m.gate.y + 20} V${a.y - 30}`, ends: [a.name, "login"], stroke: line(a.name), w: 0, cls: "stub" });
    // Apps that use each other, as arcs over the row.
    for (const l of m.links) {
      const a = m.apps.find((x) => x.name === l.from), b = m.apps.find((x) => x.name === l.to);
      if (!a || !b) continue;
      const lift = Math.min(46, Math.abs(a.x - b.x) * 0.2 + 14);
      out.push({ id: `${l.from}-${l.to}-${l.via}`, d: `M${a.x.toFixed(1)} ${a.y - 28} Q${((a.x + b.x) / 2).toFixed(1)} ${Math.min(a.y, b.y) - 28 - lift} ${b.x.toFixed(1)} ${b.y - 28}`, ends: [l.from, l.to], stroke: "var(--accent)", w: width(l.used), used: l.used, cls: "talk", idle: true });
    }
    // The world.
    for (const w of m.world) {
      if (w.to === "gate") {
        out.push({ id: `${w.key}-gate`, d: `M${w.x} ${w.y + 26} V${m.gate.y - 22}`, ends: [w.key, "login"], stroke: "var(--wire2)", w: 0, ext: true });
        for (const name of w.apps) {
          const a = m.apps.find((x) => x.name === name)!;
          out.push({ id: `${w.key}-${name}`, d: `M${w.x + 30} ${w.y + 26} C${w.x + 30} 130 ${a.x} 120 ${a.x} ${a.y - 30}`, ends: [w.key, name], stroke: "var(--wire2)", w: 0, ext: true, idle: true });
        }
      } else if (w.to === "frame") out.push({ id: `${w.key}-frame`, d: `M${w.x} ${m.frame.y + m.frame.h} V${w.y - 26}`, ends: [w.key], stroke: "var(--ok)", w: 0, ext: true, cls: "bkl" });
      else out.push({ id: `${w.key}-${w.to}`, d: `M${w.x} ${m.sy + SH + 2} V${w.y - 26}`, ends: [w.key, w.to], stroke: "var(--wire2)", w: 0, ext: true });
    }
    return out;
  });
  // The busiest lines, each against the biggest of its own unit: these move while the map is calm.
  const busy = $derived(
    new Set(
      lines
        .filter((l) => l.used)
        .sort((a, b) => b.used!.count / (top.get(b.used!.unit) || 1) - a.used!.count / (top.get(a.used!.unit) || 1))
        .slice(0, 6)
        .map((l) => l.id),
    ),
  );
  const moves = (l: Line) => !!l.used && !reduce && !cut(l) && (look ? on(l) : flow || busy.has(l.id));
  // Lines rest in the wire color; looked at or measured, an app's line takes its brand
  // color, and a grey brand takes the ink when looked at and the darker wire in the flow.
  const stroke = (l: Line) => (l.ext || l.cls === "talk" || (flow && l.used) || on(l) ? l.stroke || (on(l) ? "var(--ink)" : "var(--wire2)") : "var(--wire)");
  const on = (l: Line) => !!look && l.ends.includes(look);
  const shown = (l: Line) => !l.idle || (!!lit && l.ends.every((e) => lit!.has(e)));
  const hover = (k: string) => ({ onpointerenter: (e: PointerEvent) => e.pointerType === "mouse" && (hov = k), onpointerleave: () => (hov = "") });
  const dim = (l: Line) => !!lit && !l.ends.every((e) => lit!.has(e));
  const key = (e: KeyboardEvent, k: string) => (e.key === "Enter" || e.key === " ") && (e.preventDefault(), onpick(k === sel ? "" : k));
  const tap = (k: string) => onpick(k === sel ? "" : k);
  const twice = (k: string) => ({ ondblclick: () => onopen?.(k) });
</script>

{#snippet icon(name: IconName, x: number, y: number, size = 22)}
  <svg class="icn" {x} {y} width={size} height={size} viewBox="0 0 256 256" aria-hidden="true"><path d={icons[name]} /></svg>
{/snippet}

<svg class="map" class:focus={!!look} class:dense={m.apps.length > 12} class:moving={flow} viewBox="0 0 1000 {m.height}" role="group" aria-label="Map of the cell: the world, the sign-in, {m.apps.length} apps and the services they share">
  <rect class="frm" x={m.frame.x} y={m.frame.y} width={m.frame.w} height={m.frame.h} rx="34" />
  <text class="lab" x={m.frame.x + 20} y={m.frame.y + 31}>Your cell</text>
  {#if m.world.some((w) => w.y < m.frame.y)}<text class="lane" x={m.frame.x + 4} y="22">Outside</text>{/if}

  {#each lines.filter(shown) as l (l.id)}
    <path id="ln-{l.id}" class="ln {l.cls ?? ''}" class:ext={l.ext} class:hi={on(l)} class:dim={dim(l)} class:cut={cut(l)} d={l.d} style:stroke={cut(l) ? "var(--bad)" : stroke(l)} style:stroke-width={l.w ? `${l.w.toFixed(1)}px` : undefined}>
      {#if l.used}<title>{l.used.count.toLocaleString("en")} {l.used.unit}</title>{/if}
    </path>
    {#if moves(l)}
      <circle class="dotf" r={flow ? (2.2 + (l.w - 1) * 0.6).toFixed(1) : 2.4} style:fill={l.stroke || "var(--ink)"}><animateMotion dur="{(flow ? 6 / l.w : 5).toFixed(1)}s" repeatCount="indefinite"><mpath href="#ln-{l.id}" /></animateMotion></circle>
    {/if}
  {/each}

  {#each m.world as w (w.key)}
    {@const wide = w.y < m.frame.y ? 208 : 148}
    <g class="node out" class:hi={lit?.has(w.key)} transform="translate({w.x} {w.y})" role="button" tabindex="0" aria-label="{w.title}: {w.sub}" aria-pressed={sel === w.key} {...hover(w.key)} {...twice(w.key)} onclick={() => tap(w.key)} onkeydown={(e) => key(e, w.key)}>
      <rect x={-wide / 2} y="-26" width={wide} height="52" rx="26" />
      <g transform="translate({104 - wide / 2} 0)">
        <rect class="ib" x="-94" y="-17" width="34" height="34" rx="17" />
        {@render icon(ICON[w.key]!, -88, -11)}
        <text class="lab" x="-50" y="-3">{w.title}</text>
        <text class="sub" x="-50" y="13">{short(w.sub, wide > 150 ? 26 : 15)}</text>
      </g>
    </g>
  {/each}

  <g class="node gate" class:hi={lit?.has("login")} role="button" tabindex="0" aria-label="The sign-in" aria-pressed={sel === "login"} {...hover("login")} {...twice("login")} onclick={() => tap("login")} onkeydown={(e) => key(e, "login")}>
    <rect x={m.frame.x + 20} y={m.gate.y - 20} width={m.frame.w - 40} height="40" rx="20" />
    {@render icon("login", m.frame.x + 34, m.gate.y - 11, 22)}
    <text class="lab" x={m.frame.x + 66} y={m.gate.y + 5}>Sign-in</text>
    <text class="sub" x={m.frame.x + 136} y={m.gate.y + 5}>one account for {m.gate.web - m.gate.open} of {m.gate.web} apps{m.gate.people ? ` · ${m.gate.people} people` : ""}{m.gate.agents ? ` · ${m.gate.agents} agents` : ""}</text>
    {#if m.gate.open}<text class="sub warn" x={m.frame.x + m.frame.w - 36} y={m.gate.y + 5} text-anchor="end">{m.gate.open} open without it</text>{/if}
  </g>

  {#each m.apps as a (a.name)}
    {@const k = markOf(a.name)}
    {@const st = stateOf(a.name)}
    <g class="node app" class:down={down.has(a.name)} class:hi={lit?.has(a.name)} transform="translate({a.x.toFixed(1)} {a.y})" role="button" tabindex="0" aria-label={a.title} aria-pressed={sel === a.name} {...hover(a.name)} {...twice(a.name)} onclick={() => tap(a.name)} onkeydown={(e) => key(e, a.name)}>
      <rect class="at" x="-25" y="-25" width="50" height="50" rx="15" style:fill={tint(a.name)} />
      {#if k && "path" in k}<svg x="-12" y="-12" width="24" height="24" viewBox="0 0 24 24" aria-hidden="true"><path d={k.path} class="lg" /></svg>
      {:else if k && "url" in k}<image href={k.url} x="-14" y="-14" width="28" height="28" />
      {:else}<text class="ini" text-anchor="middle" y="5">{a.title.split(/\s+/).map((w) => w[0]).join("").slice(0, 2).toUpperCase()}</text>{/if}
      {#if st}<circle class="st {st}" cx="20" cy="-20" r="6" />{/if}
      <text class="sub" text-anchor="middle" y="44">{short(label(a), 14)}</text>
    </g>
  {/each}

  {#each m.services as s (s.key)}
    <g class="node svc" class:hi={lit?.has(s.key)} transform="translate({s.x.toFixed(1)} {m.sy})" role="button" tabindex="0" aria-label="{s.title}: {s.metric}" aria-pressed={sel === s.key} {...hover(s.key)} {...twice(s.key)} onclick={() => tap(s.key)} onkeydown={(e) => key(e, s.key)}>
      <rect class="card" width={SW} height={SH} rx="22" />
      <rect class="ib" x="14" y="14" width="36" height="36" rx="18" />
      {@render icon(ICON[s.key]!, 21, 21)}
      <text class="lab" x="14" y="72">{s.title}</text>
      <text class="sub" x="14" y="89">{s.sub}</text>
      <text class="met" x="14" y="110">{short(s.metric, 19)}</text>
      {#each s.users.slice(0, 14) as u, i (u)}<rect x={14 + i * 8} y="119" width="6" height="6" rx="1.5" style:fill={tint(u)} />{/each}
    </g>
  {/each}
</svg>

<style>
  .map {
    --wire: color-mix(in oklch, var(--ink) 18%, transparent);
    --wire2: color-mix(in oklch, var(--ink) 32%, transparent);
  }
  .map.dense {
    --wire: color-mix(in oklch, var(--ink) 11%, transparent);
  }
  .map {
    display: block;
    width: 100%;
    height: auto;
  }
  text {
    font-family: var(--font);
    fill: var(--ink);
  }
  .lab {
    font-size: var(--t-body);
    font-weight: 600;
  }
  .sub {
    font-size: var(--t-micro);
    fill: var(--mute);
  }
  .sub.warn {
    fill: var(--warn);
  }
  .met {
    font-size: var(--t-sm);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }
  .lane {
    font-size: var(--t-micro);
    letter-spacing: var(--tr-c);
    text-transform: uppercase;
    fill: var(--mute);
    font-weight: 600;
  }
  .ln {
    fill: none;
    stroke-width: 1.5;
    stroke-linecap: round;
    transition: opacity var(--d1) var(--ease);
  }
  .ln.ext {
    stroke-dasharray: 3 5;
  }
  .ln.bkl {
    stroke-dasharray: 2 6;
  }
  .ln.talk {
    opacity: 0.7;
  }
  .moving .ln:not(.hi) {
    opacity: 0.6;
  }
  .ln.hi {
    stroke-width: 2.6;
    opacity: 1;
  }
  .ln.dim {
    opacity: 0.07;
  }
  .node {
    cursor: pointer;
    outline: 0;
    transition: opacity var(--d1) var(--ease);
  }
  .focus .node:not(.hi) {
    opacity: 0.32;
  }
  .node:focus-visible rect:first-child {
    stroke: var(--accent);
    stroke-width: 2.5;
  }
  .frm {
    fill: color-mix(in oklch, var(--accent-soft) 45%, transparent);
    stroke: var(--ok);
    stroke-width: 2;
    stroke-dasharray: 2 9;
    stroke-linecap: round;
  }
  .card,
  .gate rect:first-child {
    fill: var(--surface);
    filter: drop-shadow(0 2px 6px rgba(0, 0, 0, 0.07));
  }
  .svc.hi .card,
  .gate.hi rect:first-child {
    stroke: var(--accent);
    stroke-width: 2;
  }
  .ib {
    fill: var(--accent-soft);
  }
  .icn {
    fill: var(--accent-ink);
  }
  .out rect:first-child {
    fill: var(--surface);
    stroke: var(--wire2);
    stroke-dasharray: 4 4;
    stroke-width: 1.2;
  }
  .out.hi rect:first-child {
    stroke: var(--accent);
    stroke-dasharray: none;
    stroke-width: 2;
  }
  .out .ib {
    fill: var(--raised);
  }
  .out .icn {
    fill: var(--ink);
  }
  .at {
    filter: drop-shadow(0 3px 6px rgba(0, 0, 0, 0.16));
  }
  .lg,
  .ini {
    fill: var(--white);
  }
  .ini {
    font-size: 15px;
    font-weight: 700;
  }
  .st {
    stroke: var(--surface);
    stroke-width: 2.5;
  }
  .st.upd,
  .st.new {
    fill: var(--accent);
  }
  .st.work {
    fill: var(--warn);
  }
  .st.need {
    fill: var(--bad);
  }
  .st.sleep {
    fill: var(--mute);
  }
  .ln.cut {
    stroke-dasharray: 2 7;
    opacity: 0.75;
  }
  .down .at,
  .down .at ~ :global(svg),
  .down image,
  .down .ini {
    opacity: 0.45;
  }
  @media (prefers-reduced-motion: no-preference) {
    .st.need {
      transform-box: fill-box;
      transform-origin: center;
      animation: breathe 1.6s ease-in-out infinite alternate;
    }
  }
  .dotf {
    opacity: 0.95;
  }
</style>
