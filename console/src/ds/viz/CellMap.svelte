<script lang="ts">
  // The map of the cell (E-552, E-1791): the world on top, the sign-in, the
  // apps, the services they share. At rest it shows the things themselves and
  // no line runs across them; point at one and its ways light up (E-584,
  // strings.ts), the rest steps back. In "data flow" what was measured runs,
  // as much as was measured. A tap keeps it lit, a second one opens its
  // place. A narrow screen gets the same map upright.
  import { letters } from "../../lib/appcolor";
  import { hueOf } from "../../lib/appcolor.svelte";
  import { calls } from "../../lib/apps";
  import { plural } from "../../lib/text";
  import type { AppState } from "../AppIcon.svelte";
  import { icons, type IconName } from "@cell/ui/icons";
  import { mark, type Mark } from "../../lib/logos";
  import { amount, gutter, related, SH, SW, tall, type CellMap, type Used } from "../../lib/cellmap";
  import Strands from "./Strands.svelte";
  import type { Strand } from "./strings";
  import { hue } from "./Wires.svelte";

  let { m: whole, sel = "", flow = false, markOf, stateOf, onpick, onopen }: { m: CellMap; sel?: string; flow?: boolean; markOf: (app: string) => Mark | undefined; stateOf: (app: string) => AppState; onpick: (key: string) => void; onopen?: (key: string) => void } = $props();
  let box = $state<HTMLElement>();
  let wide = $state(0);
  const m = $derived(wide && wide < 760 ? tall(whole, wide) : whole);
  const gx = $derived(m.frame.x + (m.tall ? 10 : 20));
  const gate = $derived(`${m.tall ? "" : "one account for "}${m.gate.web - m.gate.open} of ${m.gate.web} apps${m.gate.people ? ` · ${plural(m.gate.people, "person", "people")}` : ""}${m.gate.agents && !m.tall ? ` · ${plural(m.gate.agents, "agent")}` : ""}`);
  // Under the pointer the map shows what a thing is wired to, as a tap does.
  let hov = $state("");
  const look = $derived(sel || hov);
  const lit = $derived(look ? related(m, look) : null);
  // Until somebody points at something, one app shows its ways, so that one sees there are some: the one with the most, of those that run.
  let met = $state(false);
  const shown = $derived(met || look || flow ? "" : ([...m.apps].filter((a) => stateOf(a.name) === "").sort((a, b) => b.uses.length + b.out.length - a.uses.length - a.out.length || b.y - a.y)[0]?.name ?? ""));
  const ICON: Record<string, IconName> = { db: "db", files: "files", mail: "mail", ai: "ai", know: "know", tools: "tools", net: "globe", lan: "lan", prov: "prov", mx: "mx", bk: "bk", login: "login" };
  const titleOf = (app: string) => m.apps.find((a) => a.name === app)?.title ?? app;
  const tint = (app: string) => {
    const k = markOf(app);
    return k && "hex" in k ? `color-mix(in oklch, #${k.hex} calc(var(--appsat, 1) * 100%), var(--app-mono))` : `var(--app-${hueOf(titleOf(app))})`;
  };
  // A line in the app's color; a black, white or grey brand draws in the ink so it still shows.
  const line = (app: string) => {
    const k = markOf(app);
    if (!k || !("hex" in k)) return "";
    const [r, g, b] = [0, 2, 4].map((i) => parseInt(k.hex.slice(i, i + 2), 16) / 255);
    return Math.max(r!, g!, b!) - Math.min(r!, g!, b!) < 0.15 ? "" : tint(app);
  };
  // The point at an app's tile in words, for whoever cannot see its color.
  const STATE: Record<string, string> = { need: ", action required", ask: ", waits for you", work: ", being repaired", upd: ", updating", new: ", being set up", sleep: ", paused" };
  const short = (s: string, n: number) => (s.length > n ? `${s.slice(0, n - 1)}…` : s);
  // Names under the services that would touch their neighbours stand in two rows.
  const crowded = (half: number) => half < 26 || m.services.some((s) => s.title.length * 5.6 > half * 2);
  // A name on two lines, broken where a word ends.
  const lines2 = (s: string, n: number): string[] => {
    if (s.length <= n) return [s];
    const at = [...s.matchAll(/[ -]/g)].map((x) => x.index + 1).filter((x) => x <= n).at(-1);
    return at ? [s.slice(0, at).trim(), short(s.slice(at), n)] : [short(s, n)];
  };
  // Of facts with commas between them, the first ones that fit.
  const facts = (s: string, n: number) => {
    while (s.length > n && s.includes(", ")) s = s.slice(0, s.lastIndexOf(", "));
    return short(s, n);
  };
  // Under a tile, what the app is for, as people say it; its name where two share a word.
  const called = $derived(calls(m.apps.map((a) => a.app)));
  const label = (a: (typeof m.apps)[number]) => called.short(a.app.name);

  // How thick a measured line is: against the biggest of its own unit.
  const top = $derived.by(() => {
    const t = new Map<string, number>();
    for (const u of [...m.measured.values(), ...m.links.flatMap((l) => (l.used ? [l.used] : []))]) t.set(u.unit, Math.max(t.get(u.unit) ?? 0, u.count));
    return t;
  });
  const share = (u?: Used) => (u ? Math.sqrt(u.count / (top.get(u.unit) || 1)) : 0);

  const down = $derived(new Set(m.apps.filter((a) => ["need", "work"].includes(stateOf(a.name))).map((a) => a.name)));
  const cut = (l: Line) => !l.ext && l.cls !== "stub" && l.ends.some((e) => down.has(e));

  // idle: a line drawn only while one of its ends is looked at, so the map stays calm.
  type Line = { id: string; d: string; ends: string[]; color: string; ext?: boolean; used?: Used; cls?: string; idle?: boolean; once?: boolean };
  const lines = $derived.by((): Line[] => {
    const out: Line[] = [];
    // Apps to the services they use, each port spread along the card's top.
    for (const s of m.services) {
      const us = m.apps.filter((a) => a.uses.includes(s.key));
      us.forEach((a, i) => {
        const q = us.length > 1 ? i / (us.length - 1) : 0.5, one = (look || shown) === a.name, mid = m.tall ? s.cx : s.x + SW / 2;
        // Alone it ends in the middle; many share the card's top.
        const px = one ? mid : m.tall ? s.cx - 14 + 28 * q : s.x + 16 + (SW - 32) * q;
        out.push({ id: `${a.name}-${s.key}`, d: gutter(m, a, px, out.length), ends: [a.name, s.key], color: line(a.name), used: m.measured.get(`${a.name}|${s.key}`) });
      });
    }
    // The sign-in: a short plug from each app behind it.
    for (const a of m.apps) if (a.signIn) out.push({ id: `${a.name}-login`, d: `M${a.x.toFixed(1)} ${m.gate.y + 20} V${a.y - 28}`, ends: [a.name, "login"], color: line(a.name), cls: "stub", idle: m.tall && a.y > m.rows[0]! });
    // Apps that use each other, as arcs over the row.
    for (const l of m.links) {
      const a = m.apps.find((x) => x.name === l.from), b = m.apps.find((x) => x.name === l.to);
      if (!a || !b) continue;
      const lift = Math.min(46, Math.abs(a.x - b.x) * 0.2 + 14);
      out.push({ id: `${l.from}-${l.to}-${l.via}`, d: `M${a.x.toFixed(1)} ${a.y - 28} Q${((a.x + b.x) / 2).toFixed(1)} ${Math.min(a.y, b.y) - 28 - lift} ${b.x.toFixed(1)} ${b.y - 28}`, ends: [l.from, l.to], color: "var(--accent)", used: l.used, cls: "talk", idle: !l.used });
    }
    // The world.
    for (const w of m.world) {
      if (w.to === "gate") {
        out.push({ id: `${w.key}-gate`, d: `M${w.x} ${w.y + 26} V${m.gate.y - 20}`, ends: [w.key, "login"], color: "", ext: true });
        for (const name of w.apps) {
          const a = m.apps.find((x) => x.name === name)!;
          out.push({ id: `${w.key}-${name}`, d: `M${w.x + 30} ${w.y + 26} C${w.x + 30} ${m.gate.y - 58} ${a.x} ${m.gate.y - 68} ${a.x} ${a.y - 30}`, ends: [w.key, name], color: line(name), ext: true, idle: true });
        }
      } else if (w.to === "frame") out.push({ id: `${w.key}-frame`, d: `M${w.x} ${m.frame.y + m.frame.h} V${w.y - 22}`, ends: [w.key], color: "var(--ok)", ext: true, once: true });
      else if (m.tall) {
        const x = m.services.find((s) => s.key === w.to)!.cx, y = m.sy + 72;
        out.push({ id: `${w.key}-${w.to}`, d: `M${x} ${y} C${x} ${y + 34} ${w.x} ${w.y - 56} ${w.x} ${w.y - 22}`, ends: [w.key, w.to], color: "", ext: true });
      } else out.push({ id: `${w.key}-${w.to}`, d: `M${w.x} ${m.sy + SH + 2} V${w.y - 26}`, ends: [w.key, w.to], color: "", ext: true });
    }
    return out;
  });
  const on = (l: Line) => (!!look && l.ends.includes(look)) || (!!shown && l.ends[0] === shown);
  // An app's ways to the services each in a color of their own, from our arc; a service's in the colors of its apps.
  const shade = (l: Line) => {
    const i = m.services.findIndex((s) => s.key === l.ends[1]);
    return i >= 0 && (look || shown) === l.ends[0] ? hue(i / (m.services.length - 1)) : l.color;
  };
  const strands = $derived(
    lines.map((l): Strand => {
      const all = !!lit && l.ends.every((e) => lit!.has(e)), broken = cut(l), part = share(l.used);
      return {
        id: l.id,
        d: l.d,
        color: shade(l) || undefined,
        // Connections: each that works is alive. Data flow: only what the cell measured, as much as it measured.
        flow: broken ? 0 : flow ? (l.used ? 0.3 + 0.7 * part : 0) : l.cls === "stub" ? 0.16 : l.ext ? 0.3 : 0.3 + 0.3 * part,
        both: !l.once && l.cls !== "stub",
        band: flow && l.used ? 2 + 4 * part : undefined,
        dashed: l.ext,
        look: !l.ext && !on(l) && !(flow && l.used) ? "away" : l.idle && !all ? "away" : broken ? (lit && !all ? "dim" : "cut") : on(l) ? "lit" : lit ? (all ? undefined : "dim") : flow && !l.used ? "dim" : undefined,
      };
    }),
  );
  // The line under the pointer says what it joins and what ran through it.
  let near = $state(""), px = $state(0), py = $state(0);
  const under = $derived(near && !hov ? lines.find((l) => l.id === near) : undefined);
  const follow = (e: PointerEvent) => {
    const r = box!.getBoundingClientRect();
    [px, py] = [e.clientX - r.left, e.clientY - r.top];
  };
  const hover = (k: string) => ({ onpointerenter: (e: PointerEvent) => e.pointerType === "mouse" && ((hov = k), (met = true)), onpointerleave: () => (hov = "") });
  const key = (e: KeyboardEvent, k: string) => (e.key === "Enter" || e.key === " ") && (e.preventDefault(), onpick(k === sel ? "" : k));
  const tap = (k: string) => onpick(k === sel ? "" : k);
  const twice = (k: string) => ({ ondblclick: () => onopen?.(k) });
</script>

{#snippet icon(name: IconName, x: number, y: number, size = 22)}
  <svg class="icn" {x} {y} width={size} height={size} viewBox="0 0 256 256" aria-hidden="true"><path d={icons[name]} /></svg>
{/snippet}

{#snippet logo(k: Mark | undefined, x: number, y: number, size: number, title: string)}
  <g>
    <title>{title}</title>
    <rect class="lt" {x} {y} width={size} height={size} rx={size * 0.26} style:fill={k && "hex" in k ? `#${k.hex}` : k ? "var(--white)" : `var(--app-${hueOf(title)})`} />
    {#if k && "path" in k}<svg x={x + size * 0.21} y={y + size * 0.21} width={size * 0.58} height={size * 0.58} viewBox="0 0 24 24" aria-hidden="true"><path d={k.path} class="lg" /></svg>
    {:else if k && "url" in k}<image href={k.url} x={x + size * 0.18} y={y + size * 0.18} width={size * 0.64} height={size * 0.64} />
    {:else}<text class="one" aria-hidden="true" text-anchor="middle" x={x + size / 2} y={y + size * 0.68}>{title.slice(0, 1).toUpperCase()}</text>{/if}
  </g>
{/snippet}

{#snippet end(k: string)}
  {@const a = m.apps.find((x) => x.name === k)}
  {@const g = a && markOf(a.name)}
  {#if a}<svg class="te" viewBox="0 0 20 20" aria-hidden="true">{@render logo(g, 0, 0, 20, a.title)}</svg>{:else}<svg class="te icn" viewBox="0 0 256 256" aria-hidden="true"><path d={icons[ICON[k]!]} /></svg>{/if}
{/snippet}

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="mapbox" bind:this={box} bind:clientWidth={wide} onpointermove={follow}>
<svg class="back" viewBox="0 0 {m.width} {m.height}" aria-hidden="true">
  <rect class="frm" x={m.frame.x} y={m.frame.y} width={m.frame.w} height={m.frame.h} rx={m.tall ? 26 : 34} />
</svg>
<Strands {strands} width={m.width} area={box} onnear={(id) => (near = id)} />
<svg class="map" class:tall={m.tall} class:focus={!!look} viewBox="0 0 {m.width} {m.height}" role="group" aria-label="Map of the cell: the world, the sign-in, {m.apps.length} apps and the services they share">

  {#each m.world as w (w.key)}
    {@const up = w.y < m.frame.y}
    {@const wide = m.tall && up ? Math.min(208, m.frame.w / m.world.filter((x) => x.y === w.y).length - 6) : up ? 208 : 148}
    {@const room = Math.floor((wide - 58) / 6)}
    {@const tx = m.tall ? -55 : -50}
    <g class="node out" class:me={look === w.key} class:hi={lit?.has(w.key)} transform="translate({w.x} {w.y})" role="button" tabindex="0" aria-label="{w.title}: {w.sub}" aria-pressed={sel === w.key} {...hover(w.key)} {...twice(w.key)} onclick={() => tap(w.key)} onkeydown={(e) => key(e, w.key)}>
      {#if m.tall && !up}
        {@const one = w.who?.length === 1 ? mark(w.who[0]!.logo) : undefined}
        <rect class="hit" x="-50" y="-22" width="100" height="72" />
        {#if one}{@render logo(one, -20, -20, 40, w.who![0]!.title)}{:else}<rect class="ib" x="-21" y="-21" width="42" height="42" rx="21" />{@render icon(ICON[w.key]!, -11, -11)}{/if}
        <text class="sub" text-anchor="middle" y="38">{short(w.title, 16)}</text>
      {:else}
      <rect x={-wide / 2} y="-26" width={wide} height="52" rx="26" />
      <g transform="translate({(m.tall ? 100 : 104) - wide / 2} 0)">
        {#if w.who?.length === 1 && mark(w.who[0]!.logo)}{@render logo(mark(w.who[0]!.logo), -94, -17, 34, w.who[0]!.title)}
        {:else}
          <rect class="ib" x="-94" y="-17" width="34" height="34" rx="17" />
          {@render icon(ICON[w.key]!, -88, -11)}
        {/if}
        <text class="lab" x={tx} y="-3">{short(w.title, m.tall ? Math.floor((wide - 50) / 7.2) : wide > 150 ? 22 : 13)}</text>{" "}
        {#if (w.who?.length ?? 0) > 1}
          {#each w.who!.slice(0, 5) as p, i}{@render logo(mark(p.logo), -50 + i * 19, 2, 16, p.title)}{/each}
        {:else}<text class="sub" x={tx} y="13">{facts(w.sub, m.tall ? room + 1 : wide > 150 ? 26 : 15)}</text>{/if}
      </g>
      {/if}
    </g>
  {/each}

  <g class="node gate" class:me={look === "login"} class:hi={lit?.has("login")} role="button" tabindex="0" aria-label="Sign-in {gate}{m.gate.open && !m.tall ? ` ${m.gate.open} open without it` : ''}" aria-pressed={sel === "login"} {...hover("login")} {...twice("login")} onclick={() => tap("login")} onkeydown={(e) => key(e, "login")}>
    <rect x={gx} y={m.gate.y - 20} width={m.frame.x * 2 + m.frame.w - gx * 2} height="40" rx="20" />
    {@render icon("login", gx + 14, m.gate.y - 11, 22)}
    <text class="lab" x={gx + 46} y={m.gate.y + 5}>Sign-in</text>{" "}
    <text class="sub" x={gx + 116} y={m.gate.y + 5}>{gate}</text>{" "}
    {#if m.gate.open && !m.tall}<text class="sub warn" x={m.frame.x + m.frame.w - 36} y={m.gate.y + 5} text-anchor="end">{m.gate.open} open without it</text>{/if}
  </g>

  {#each m.apps as a (a.name)}
    {@const k = markOf(a.name)}
    {@const st = stateOf(a.name)}
    {@const name = lines2(label(a), m.tall ? 12 : 13)}
    <g class="node app" class:down={down.has(a.name)} class:hi={lit?.has(a.name)} class:shown={shown === a.name} transform="translate({a.x.toFixed(1)} {a.y})" role="button" tabindex="0" aria-label="{label(a) === a.title ? a.title : `${label(a)}, ${a.title}`}{STATE[st] ?? ''}" aria-pressed={sel === a.name} {...hover(a.name)} {...twice(a.name)} onclick={() => tap(a.name)} onkeydown={(e) => key(e, a.name)}>
      <rect class="at" x="-25" y="-25" width="50" height="50" rx="15" style:fill={k && "url" in k ? "var(--white)" : tint(a.name)} />
      {#if k && "path" in k}<svg x="-12" y="-12" width="24" height="24" viewBox="0 0 24 24" aria-hidden="true"><path d={k.path} class="lg" /></svg>
      {:else if k && "url" in k}<image href={k.url} x="-14" y="-14" width="28" height="28" />
      {:else}<text class="ini" aria-hidden="true" text-anchor="middle" y="5">{letters(a.title).split(" ").map((w) => w[0]).join("").slice(0, 2).toUpperCase()}</text>{/if}
      {#if st}<circle class="st {st}" cx="20" cy="-20" r="6" />{/if}
      <text class="sub" text-anchor="middle" y="43">{name[0]}{#if name[1]}<tspan x="0" dy="13">{name[1]}</tspan>{/if}</text>
    </g>
  {/each}

  {#each m.services as s, i (s.key)}
    <g class="node svc" class:me={look === s.key} class:hi={lit?.has(s.key)} transform="translate({s.x.toFixed(1)} {m.sy})" role="button" tabindex="0" aria-label="{s.title}: {s.metric}" aria-pressed={sel === s.key} {...hover(s.key)} {...twice(s.key)} onclick={() => tap(s.key)} onkeydown={(e) => key(e, s.key)}>
      {#if m.tall}
        {@const x = s.cx - s.x}
        <rect class="hit" width={x * 2} height="80" />
        <rect class="ib" x={x - 21} y="4" width="42" height="42" rx="21" />
        {@render icon(ICON[s.key]!, x - 11, 14)}
        <text class="sub" text-anchor="middle" {x} y={crowded(x) && i % 2 ? 76 : 63}>{s.title}</text>
      {:else}
      <rect class="card" width={SW} height={SH} rx="22" />
      <rect class="ib" x="14" y="14" width="36" height="36" rx="18" />
      {@render icon(ICON[s.key]!, 21, 21)}
      <text class="lab" x="14" y="70">{s.title}</text>{" "}
      <text class="sub" x="14" y="87">{short(s.metric, 21)}</text>
      {/if}
    </g>
  {/each}
</svg>
{#if under}
  <div class="tip" class:left={px > (box?.clientWidth ?? 0) / 2} style:translate="{px}px {py}px">{@render end(under.ends[0]!)}{#if under.ends[1]}<i></i>{@render end(under.ends[1])}{/if}{#if under.used}<b>{amount(under.used)}</b>{:else if under.ends.some((e) => down.has(e))}<b class="off">down</b>{/if}</div>
{/if}
</div>

<style>
  .mapbox {
    position: relative;
  }
  .back {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
  }
  .map {
    position: relative;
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
  .tall .lab {
    font-size: var(--t-sm);
  }
  .tall .out .lab {
    font-size: var(--t-cap);
  }
  .sub {
    font-size: var(--t-micro);
    fill: var(--mute);
  }
  /* Lines pass behind a name, never through it. */
  .app .sub {
    paint-order: stroke;
    stroke: var(--bg-page);
    stroke-width: 5px;
    stroke-linejoin: round;
  }
  .sub.warn {
    fill: var(--warn-ink);
  }
  .tip {
    position: absolute;
    left: 14px;
    top: 14px;
    display: flex;
    align-items: center;
    gap: 7px;
    height: 34px;
    padding: 0 12px 0 7px;
    border-radius: var(--r-pill);
    background: color-mix(in oklch, var(--surface) 82%, transparent);
    backdrop-filter: blur(var(--blur, 12px));
    box-shadow: var(--shadow-sm), inset 0 0 0 1px var(--hl);
    font-size: var(--t-cap);
    white-space: nowrap;
    pointer-events: none;
    animation: fadein 0.15s ease both;
  }
  .tip.left {
    left: auto;
    right: calc(100% + 10px);
  }
  .tip i {
    width: 14px;
    border-top: 1.5px solid var(--mute);
  }
  .tip b {
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }
  .tip .off {
    color: var(--bad);
  }
  .te {
    width: 20px;
    height: 20px;
  }
  .te.icn {
    width: 17px;
    height: 17px;
  }
  .lt {
    stroke: color-mix(in oklch, var(--ink) 16%, transparent);
    stroke-width: 0.5;
  }
  .one {
    font-size: 10px;
    font-weight: 700;
    fill: var(--white);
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
    fill: var(--bg-page);
    stroke: var(--hl);
    stroke-width: 1;
  }
  .card,
  .gate rect:first-child {
    fill: var(--surface);
    filter: drop-shadow(0 2px 6px rgba(0, 0, 0, 0.07));
  }
  .svc.me .card,
  .gate.me rect:first-child {
    stroke: var(--accent);
    stroke-width: 2;
  }
  .ib {
    fill: var(--accent-soft);
  }
  .hit {
    fill: transparent;
  }
  .icn {
    fill: var(--accent-ink);
  }
  .out rect:first-child:not(.hit) {
    fill: var(--bg-page);
  }
  .out.me rect:first-child:not(.hit) {
    stroke: var(--accent);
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
  .app > * {
    transform-box: view-box;
    transition: scale var(--d2) var(--ease);
  }
  .app:hover > :not(.sub) {
    scale: 1.08;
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
  .st.ask {
    fill: var(--ink);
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
  .down .at,
  .down .at ~ :global(svg),
  .down image {
    opacity: 0.45;
  }
  .down .ini {
    fill: var(--ink);
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-lv]) .st.need {
      transform-box: fill-box;
      transform-origin: center;
      animation: breathe 1.6s ease-in-out infinite alternate;
    }
  }
</style>
