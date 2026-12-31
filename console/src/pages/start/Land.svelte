<script lang="ts">
  // The cell as it stands (E-1830): the servers, as wide as their memory, with
  // the apps on them; behind them the sign-in, in front what they share, and
  // outside what the cell talks to. At rest no line runs across it (E-1791):
  // point at something and its ways light up, the rest steps back. In "Data
  // flow" what was measured runs, as much as was measured.
  import type { IconName } from "@cell/ui/icons";
  import Icon from "@cell/ui/Icon.svelte";
  import { amount, related, type CellMap, type Used } from "../../lib/cellmap";
  import { mark, type Mark } from "../../lib/logos";
  import AppIcon, { STATE_LABEL, type AppState } from "../../ds/AppIcon.svelte";
  import { phone } from "../../ds/phone.svelte";
  import { placeOf } from "../../ds/where";
  import Diorama from "../../ds/viz/Diorama.svelte";
  import Strands from "../../ds/viz/Strands.svelte";
  import type { Strand } from "../../ds/viz/strings";
  import { groundOf } from "../../ds/viz/tile";
  import { lying, RISE, TURN } from "../../ds/viz/view";
  import { hue } from "../../ds/viz/Wires.svelte";
  import { APP, away, between, fromDoor, land, outward, past, SERVICE, spot, toShared, UP, WALL, way, type Server } from "./landplan";

  type Stand = Server & { name: string; /** Where there is little room. */ short?: string; note?: string };
  let { m, servers, full, ownAt, hung, sel = "", flow = false, icons, markOf, stateOf, onpick, onopen }: { m: CellMap; servers: Stand[]; /** How full a shared store is, 0 to 1. */ full: Record<string, number>; /** People's assistants or own apps on a server, by their key. */ ownAt: (k: string) => { icon: IconName; title: string; count: number } | undefined; /** Apps that run and still need somebody. */ hung: string[]; sel?: string; flow?: boolean; icons: Record<string, IconName>; markOf: (app: string) => Mark | undefined; stateOf: (app: string) => AppState; onpick: (key: string) => void; onopen: (key: string) => void } = $props();

  let box = $state<HTMLElement>(), wide = $state(0), hov = $state("");
  const small = $derived(phone.current || wide < 720);
  const l = $derived(wide ? land({ servers, shared: m.services.map((x) => x.key), wide, narrow: small, tallest: small ? 620 : Math.min(780, Math.max(540, wide * 0.42)) }) : undefined);
  /** How large what is written on the ground is. */
  const write = $derived(small ? 0.72 : Math.max(0.8, l?.k ?? 1));
  const look = $derived(sel || hov);
  const near = (k: string) => {
    const v = servers.find((x) => x.key === k);
    if (!v) return related(m, k);
    // A server: its apps, and the apps elsewhere that need one of them.
    return new Set([k, ...v.apps, ...m.links.filter((x) => v.apps.includes(x.to)).map((x) => x.from)]);
  };
  const lit = $derived(look ? near(look) : null);
  // Until somebody points at something, one app shows its ways, so that one sees there are some.
  let met = $state(false);
  const open = $derived(m.apps.filter((a) => a.web && !a.signIn).map((a) => a.name));
  const shown = $derived(met || look || flow || small ? "" : ([...m.apps].filter((a) => stateOf(a.name) === "").sort((a, b) => b.uses.length + b.out.length - a.uses.length - a.out.length)[0]?.name ?? ""));

  const byName = $derived(new Map(m.apps.map((a) => [a.name, a])));
  const title = (k: string) => byName.get(k)?.title ?? m.services.find((x) => x.key === k)?.title ?? m.world.find((x) => x.key === k)?.title ?? servers.find((x) => x.key === k)?.name ?? ownAt(k)?.title ?? "Sign-in";
  const also = $derived.by(() => {
    const out: Record<string, string[]> = {};
    for (const k of [...m.apps.map((a) => a.name), ...m.services.map((x) => x.key), ...m.world.map((x) => x.key), ...servers.map((x) => x.key)]) for (const x of near(k)) if (x !== k) (out[x] ??= []).push(k);
    return out;
  });
  const DOT: Partial<Record<AppState, string>> = { need: "var(--bad)", work: "var(--warn)", ask: "var(--ink)", upd: "var(--accent)", new: "var(--accent)", sleep: "var(--mute)" };
  const tops = $derived(
    !l ? [] : [
      ...l.apps.map((a) => ({ key: a.key, size: l.tile, ...(ownAt(a.key) ? { icon: ownAt(a.key)!.icon } : { mark: markOf(a.key), title: title(a.key) }), dot: DOT[stateOf(a.key)] ?? (open.includes(a.key) || hung.includes(a.key) ? "var(--warn)" : undefined), dim: !!lit && !lit.has(a.key) })),
      ...l.shared.map((a) => ({ key: a.key, size: l.block, icon: icons[a.key]!, dim: !!lit && !lit.has(a.key) })),
    ],
  );
  const scene = $derived(l && { land: l, tints: l.apps.map((a) => (ownAt(a.key) ? "var(--app-mono)" : groundOf(title(a.key), markOf(a.key)))), also, full });

  /* What is outside: above the sign-in who comes in, before the services where they lead. */
  const chips = $derived.by(() => {
    if (!l) return [];
    const far = Math.cos(TURN) * Math.sin(RISE), apart = small ? 40 : 56;
    const up = m.world.filter((w) => w.to === "gate"), out = m.world.filter((w) => w.to !== "gate");
    let low = -Infinity;
    return [
      ...up.map((w, i) => ({ w, up: true, path: outward(l.a * (up.length > 1 ? -0.3 + i * 0.3 : -0.18), l, 62 * l.k) })),
      ...out.map((w) => ({ w, i: l.shared.findIndex((x) => x.key === w.to) })).filter((x) => x.i >= 0).sort((x, y) => y.i - x.i).map(({ w, i }) => {
        // Each stands clear below the one before it.
        const least = 40 * l.k, y = spot(...away(l.shared[i]!, l, least).at(-1)!)[1], more = Math.max(0, low + apart - y);
        low = y + more;
        return { w, up: false, path: away(l.shared[i]!, l, least + more / far) };
      }),
    ].map((x) => {
      const [px, py] = spot(...x.path.at(-1)!);
      return { ...x, x: px + l.width / 2, y: py + l.high / 2 };
    });
  });

  /* The ways. How thick a measured one is: against the biggest of its own unit. */
  const most = $derived.by(() => {
    const t = new Map<string, number>();
    for (const u of [...m.measured.values(), ...m.links.flatMap((x) => (x.used ? [x.used] : []))]) t.set(u.unit, Math.max(t.get(u.unit) ?? 0, u.count));
    return t;
  });
  const down = $derived(new Set(m.apps.filter((a) => ["need", "work"].includes(stateOf(a.name))).map((a) => a.name)));
  type Line = { id: string; d: string; ends: [string, string]; color?: string; ext?: boolean; /** Past the sign-in. */ free?: boolean; used?: Used; once?: boolean };
  const lines = $derived.by((): Line[] => {
    if (!l) return [];
    const at = new Map(l.apps.map((a) => [a.key, a])), out: Line[] = [];
    for (const [i, s] of l.shared.entries())
      for (const u of m.services.find((x) => x.key === s.key)!.users) out.push({ id: `${u}-${s.key}`, d: way(toShared(at.get(u)!, s, l, i), l), ends: [u, s.key], color: hue(l.shared.length > 1 ? i / (l.shared.length - 1) : 0.5), used: m.measured.get(`${u}|${s.key}`) });
    for (const a of m.apps) if (a.signIn && a.web) out.push({ id: `${a.name}-login`, d: way(fromDoor(at.get(a.name)!, l, 2), l), ends: [a.name, "login"], once: true });
    const net = chips.find((c) => c.w.key === "net");
    for (const a of open) out.push({ id: `${a}-free`, d: way(past(at.get(a)!, l, net?.path.at(-1)), l), ends: [a, net ? "net" : "login"], color: "var(--warn)", free: true });
    for (const x of m.links) out.push({ id: `${x.from}-${x.to}-${x.via}`, d: way(between(at.get(x.from)!, at.get(x.to)!, l, 5), l), ends: [x.from, x.to], color: "var(--accent)", used: x.used });
    for (const c of chips) out.push({ id: `${c.w.key}-out`, d: way(c.path, l), ends: [c.w.key, c.w.to === "gate" ? "login" : c.w.to], ext: true });
    return out;
  });
  const on = (x: Line) => (!!look && (x.ends.includes(look) || (servers.some((v) => v.key === look) && x.ends.every((e) => lit!.has(e))))) || (!!shown && x.ends[0] === shown) || (!!x.free && !look && !flow);
  const strands = $derived(
    lines.map((x): Strand => {
      const all = !!lit && x.ends.every((e) => lit!.has(e)), broken = !x.ext && x.ends.some((e) => down.has(e)), part = x.used ? Math.sqrt(x.used.count / (most.get(x.used.unit) || 1)) : 0;
      return {
        id: x.id,
        d: x.d,
        color: x.color,
        flow: broken ? 0 : flow ? (x.used ? 0.3 + 0.7 * part : 0) : x.ext ? 0.3 : 0.3 + 0.3 * part,
        both: !x.once,
        band: flow && x.used ? 2 + 4 * part : undefined,
        dashed: x.ext,
        look: !x.ext && !on(x) && !(flow && x.used) ? "away" : broken ? (lit && !all ? "dim" : "cut") : on(x) ? "lit" : lit ? (all ? undefined : "dim") : undefined,
      };
    }),
  );

  /* What the pointer is at says its name. */
  let line = $state(""), px = $state(0), py = $state(0);
  const under = $derived(line && !hov ? lines.find((x) => x.id === line) : undefined);
  const plate = (k: string) => {
    const t = l && (l.apps.find((a) => a.key === k) ?? l.shared.find((a) => a.key === k));
    if (!l || !t) return undefined;
    const [x, y] = spot(t.x, UP + (t.on < 0 ? SERVICE * l.k : APP) + 12, t.z), st = byName.has(k) ? stateOf(k) : "";
    return { x: x + l.width / 2, y: y + l.high / 2 - l.tile * 0.62, text: title(k), more: ownAt(k) ? String(ownAt(k)!.count) : hung.includes(k) ? "needs a look" : st ? STATE_LABEL[st] : m.services.find((s) => s.key === k)?.metric };
  };
  /** One that is open to everyone says so left of its server, where nothing stands, else over itself. */
  const freed = (k: string) => {
    const t = l!.apps.find((a) => a.key === k), v = t && l!.servers[t.on]!;
    if (!t || !v) return undefined;
    const beside = !l!.servers.some((o) => o !== v && Math.abs(o.z - v.z) < v.b / 2 && o.x < v.x), [x, y] = spot(v.x - v.a / 2 - 8 * l!.k, 0, t.z);
    return { ...(beside ? { x: Math.max(small ? 64 : 172, x + l!.width / 2), y: y + l!.high / 2 } : plate(k)!), text: title(k), more: small ? undefined : "without sign-in", warn: true, beside };
  };
  // At rest the app whose ways are lit says who it is, and one that is open to everyone.
  const plates = $derived(hov ? [plate(hov)] : look || flow ? [] : [...open.slice(0, small ? 1 : 2).map(freed), ...(shown && !open.includes(shown) ? [plate(shown)] : [])]);
  const follow = (e: PointerEvent) => {
    const r = placeOf(box!);
    [px, py] = [e.clientX - r.left, e.clientY - r.top];
  };
  const tap = (k: string) => ((met = true), onpick(k === sel ? "" : k));
  const over = (k: string) => ({ onpointerenter: (e: PointerEvent) => e.pointerType === "mouse" && ((hov = k), (met = true)), onpointerleave: () => (hov = ""), onclick: () => tap(k), ondblclick: () => onopen(k), "aria-pressed": sel === k });
  /** Lies on the ground, from this point to the right. */
  const flat = (x: number, up: number, z: number) => lying(TURN, x, up - UP, z, l!.width / 2, l!.high / 2);
</script>

{#snippet end(k: string)}{#if byName.has(k)}<AppIcon title={title(k)} mark={markOf(k)} size={20} />{:else}<Icon name={icons[k] ?? "server"} size={16} />{/if}{/snippet}

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="land" bind:this={box} bind:clientWidth={wide} style:height={l ? `${l.high}px` : "540px"} onpointermove={follow}>
  {#if l && scene}
    <Diorama label="Your cell: {servers.map((v) => `${v.name} with ${v.apps.length} apps`).join(', ')}" high={l.high} data={scene} kind="land" {tops} firm lift={8} bind:hot={() => look, (k) => ((hov = k), k && (met = true))} onpick={tap} />
    <Strands {strands} width={l.width} area={box} onnear={(id) => (line = id)} />
    {#each l.servers as v, i (v.key)}
      {@const s = servers[i]!}
      {@const room = (v.a - 6) / (7.4 * write)}
      {@const name = (small || s.dead || s.name.length > room) && s.short ? s.short : s.name}
      <button type="button" class="on" class:dim={lit && !lit.has(v.key) && !s.apps.includes(look)} style:--k={write} style:transform={flat(v.x - v.a / 2 + 10, 0, v.z + v.b / 2 + 4 * l.k)} {...over(v.key)}><b style:max-width="{Math.round(v.a)}px">{name}</b>{#if s.note && !small && (s.dead || name.length + s.note.length + 2 < room)}<small>{s.note}</small>{/if}</button>
    {/each}
    {#each small ? [] : l.shared as a (a.key)}
      <span class="on mid" class:dim={lit && !lit.has(a.key)} style:--k={write} style:transform={flat(a.x, UP, a.z + l.block / 2 + 4 * l.k)}><b>{title(a.key)}</b></span>
    {/each}
    <button type="button" class="on" class:dim={lit && !lit.has("login")} style:--k={write} style:transform={small ? flat(l.a / 2 + 6, 0, l.wall.z - 8) : flat(-l.a / 2 + 8, 0, l.wall.z + 8 * l.k)} {...over("login")}><b>Sign-in</b>{#if l.k > 0.9}<small>{m.gate.web - m.gate.open} of {m.gate.web} apps</small>{/if}</button>
    {#if l.base}<span class="on" class:dim={lit && !l.shared.some((a) => lit.has(a.key))} style:--k={write} style:transform={flat(l.base.x - l.base.a / 2 + 10, 0, l.base.z + l.base.b / 2 + 4 * l.k)}><b>Shared by all</b></span>{/if}
    {#each chips as c (c.w.key)}
      {@const one = c.w.who?.length === 1 ? mark(c.w.who[0]!.logo) : undefined}
      <button type="button" class="chip" class:small aria-label={small ? c.w.title : undefined} class:up={c.up} class:dim={lit && !lit.has(c.w.key)} style={small ? `left: ${Math.min(l.width - 42, Math.max(6, c.x - 18))}px` : c.up ? `left: max(8px, ${c.x - 80}px)` : `right: max(8px, ${l.width - c.x - 80}px)`} style:top="{c.y}px" {...over(c.w.key)}>
        {#if one}<AppIcon title={c.w.who![0]!.title} mark={one} size={small ? 26 : 30} />{:else}<i><Icon name={icons[c.w.key]!} size={17} /></i>{/if}
        {#if !small}<span><b>{c.w.title}</b>{#if (c.w.who?.length ?? 0) > 1}<em>{#each c.w.who!.slice(0, 5) as p, j (j)}<AppIcon title={p.title} mark={mark(p.logo)} size={16} />{/each}</em>{:else}<small>{c.w.sub}</small>{/if}</span>{/if}
      </button>
    {/each}
    {#each plates as p, i (i)}{#if p}<div class="tag" class:small class:warn={"warn" in p} class:beside={"beside" in p && p.beside} style:left="{p.x}px" style:top="{p.y}px" style:max-width={"beside" in p && p.beside ? `${p.x - 8}px` : undefined}><b>{p.text}</b>{#if p.more}<small>{p.more}</small>{/if}</div>{/if}{/each}
    {#if under}
      <div class="tip" class:left={px > wide / 2} style:translate="{px}px {py}px">{@render end(under.ends[0])}<i></i>{@render end(under.ends[1])}{#if under.used}<b>{amount(under.used)}</b>{:else if under.ends.some((e) => down.has(e))}<b>down</b>{/if}</div>
    {/if}
  {/if}
</div>

<style>
  .land {
    position: relative;
  }
  .land :global(> canvas) {
    pointer-events: none;
  }
  /* Written on the ground. */
  .on {
    position: absolute;
    left: 0;
    top: 0;
    display: flex;
    align-items: baseline;
    gap: 0.6em;
    padding: 0.2em 0;
    border: 0;
    background: none;
    transform-origin: 0 0;
    font: inherit;
    font-size: calc(13px * var(--k));
    line-height: 1.2;
    white-space: nowrap;
    color: var(--ink);
    /* A way that runs under it leaves it readable. */
    text-shadow: 0 0 3px var(--surface), 0 0 3px var(--surface), 0 0 5px var(--surface), 0 0 7px var(--surface);
    transition: opacity var(--d2) var(--ease);
  }
  button.on {
    cursor: pointer;
  }
  .on:not(.mid) {
    padding: 0.1em 0.35em;
    border-radius: 5px;
    background: color-mix(in oklab, var(--surface) 72%, transparent);
  }
  .on:not(.mid) b {
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .on b {
    font-weight: 600;
  }
  .on small {
    font-size: 0.86em;
    color: var(--t2);
  }
  .mid {
    width: 0;
    justify-content: center;
    text-shadow: none;
    pointer-events: none;
  }
  .dim {
    opacity: 0.35;
  }
  .chip {
    position: absolute;
    display: flex;
    align-items: center;
    gap: 10px;
    min-height: 48px;
    padding: 4px 18px 4px 9px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--raised);
    box-shadow: var(--shadow-sm);
    font: inherit;
    text-align: left;
    white-space: nowrap;
    cursor: pointer;
    transition: opacity var(--d2) var(--ease);
  }
  .chip.up {
    translate: 0 -100%;
  }
  .chip.small {
    justify-content: center;
    width: 36px;
    min-height: 36px;
    padding: 0;
    border-radius: 50%;
  }
  .chip > i {
    display: grid;
    place-items: center;
    width: 30px;
    height: 30px;
    border-radius: 50%;
    background: var(--tint-ink);
  }
  .chip span {
    display: grid;
    gap: 1px;
  }
  .chip b {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .chip small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .chip em {
    display: flex;
    gap: 3px;
  }
  .tag,
  .tip {
    position: absolute;
    z-index: 2;
    display: flex;
    align-items: center;
    gap: 7px;
    height: 32px;
    padding: 0 12px;
    border-radius: var(--r-pill);
    background: var(--primary);
    color: var(--on-primary);
    font-size: var(--t-sm);
    white-space: nowrap;
    pointer-events: none;
  }
  .tag {
    translate: -50% -100%;
  }
  .tag.beside {
    flex-wrap: wrap;
    gap: 0 7px;
    height: auto;
    min-height: 32px;
    padding: 5px 12px;
    border-radius: 16px;
    white-space: normal;
    translate: -100% -50%;
  }
  .tag.warn small {
    opacity: 1;
  }
  .tag.small.warn {
    height: 24px;
    padding: 0 8px;
    font-size: var(--t-cap);
  }
  .tag.warn {
    background: var(--warn);
    color: #1a1204;
  }
  .tag small {
    opacity: 0.7;
  }
  .tag b,
  .tip b {
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }
  .tip {
    left: 14px;
    top: 14px;
  }
  .tip.left {
    left: auto;
    right: calc(100% + 10px);
  }
  .tip i {
    width: 14px;
    border-top: 1.5px solid currentColor;
  }
</style>
