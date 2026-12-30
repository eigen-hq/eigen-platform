<script lang="ts">
  // The services a cell talks to (E-1834): the cell in the middle, each
  // service around it with its line, and below what they are for. A line
  // opens to what exactly leaves, and lights its services in the picture.
  import type { BExit } from "../../lib/boundary";
  import type { Mark } from "../../lib/logos";
  import { sentence } from "../../lib/soul";
  import { plural } from "../../lib/text";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import Mascot from "@cell/ui/Mascot.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Glance from "../../ds/page/Glance.svelte";
  import Ok from "../../ds/page/Ok.svelte";
  import Opens from "../../ds/page/Opens.svelte";
  import Strands from "../../ds/viz/Strands.svelte";
  import { hue } from "../../ds/viz/Wires.svelte";

  let { list, markOf, usedBy }: { list: BExit[]; markOf: (e: BExit) => Mark | undefined; usedBy: (e: BExit) => string } = $props();

  type Use = { key: string; label: string; icon: IconName };
  const USES: Record<string, Use> = {
    backup: { key: "backup", label: "Backups", icon: "backup" },
    mail: { key: "mail", label: "Mail", icon: "mail" },
    channel: { key: "channel", label: "Warnings", icon: "bell" },
    ping: { key: "ping", label: "Sign of life", icon: "clock" },
    agent: { key: "agent", label: "Agents", icon: "robot" },
    tool: { key: "tool", label: "Tools", icon: "wrench" },
    web: { key: "web", label: "Web search", icon: "search" },
    service: { key: "service", label: "Sign-in", icon: "key" },
  };
  // The API gives the sign of life this name.
  const useOf = (e: BExit) => USES[e.kind === "channel" && e.name === "ping" ? "ping" : e.kind] ?? USES.service!;
  const things = $derived(list.map((e, i) => ({ e, use: useOf(e), at: `out${i}`, a: -Math.PI / 2 + ((i + 0.5) / list.length) * 2 * Math.PI })));
  const uses = $derived(Object.values(USES).filter((u) => things.some((t) => t.use === u)));
  let open = $state("");
  const lit = (t: (typeof things)[number]) => !open || t.use.key === open;
  // A spoke each, from the rim of the face to the rim of its service.
  let w = $state(0), h = $state(0);
  const spot = (a: number) => [w * (0.5 + 0.41 * Math.cos(a)), h * (0.5 + 0.36 * Math.sin(a))] as const;
  const spokes = $derived(!w ? [] : things.map((t) => {
    const [x, y] = spot(t.a), dx = x - w / 2, dy = y - h / 2, n = Math.hypot(dx, dy);
    const on = (d: number) => `${w / 2 + (dx / n) * d} ${h / 2 + (dy / n) * d}`;
    return { id: t.at, d: `M${on(40)}L${on(n - 30)}`, color: hue(x / w), flow: lit(t) ? 0.5 : 0, look: lit(t) ? ("lit" as const) : ("dim" as const) };
  }));
</script>

{#snippet face(t: (typeof things)[number], size: number)}
  {@const m = markOf(t.e)}
  {#if m}<AppIcon title={t.e.name} mark={m} {size} />{:else}<span class="ic" style:--s="{size}px" title={t.e.name}><Icon name={t.use.icon} size={Math.round(size * 0.46)} /></span>{/if}
{/snippet}

{#snippet body()}
  {@const those = things.filter((t) => t.use.key === open)}
  {#each [...new Set(those.map((t) => t.e.data ?? ""))].filter(Boolean) as data (data)}<p class="what">{sentence(data)}.</p>{/each}
  <ul>
    {#each those as t (t.at)}<li>{@render face(t, 32)}<span><b>{t.e.name}</b><small>{[usedBy(t.e), t.e.host, t.e.region && `region ${t.e.region}`].filter(Boolean).join(", ")}</small></span>{#if t.e.encrypted}<Ok text="encrypted" />{/if}</li>{/each}
  </ul>
{/snippet}

<Glance says="{plural(list.length, 'service')} get only what they need.">
  {#snippet pic()}
    <div class="hub" class:few={list.length < 4} bind:clientWidth={w} bind:clientHeight={h}>
      {#if w}<Strands strands={spokes} width={w} />{/if}
      <span class="me"><Mascot mood="neutral" size={64} ring /></span>
      {#if w}{#each things as t (t.at)}{@const [x, y] = spot(t.a)}<span class="out" class:dim={!lit(t)} style:left="{x}px" style:top="{y}px">{@render face(t, 44)}</span>{/each}{/if}
    </div>
  {/snippet}
  <Opens bind:open lines={uses.map((u) => { const n = things.filter((t) => t.use === u); return { key: u.key, icon: u.icon, name: u.label, is: n.length === 1 && n[0]!.e.name !== u.label && u.key !== "ping" && u.key !== "web" ? n[0]!.e.name : n.length > 1 ? plural(n.length, "service") : "", body }; })} />
</Glance>

<style>
  .hub {
    position: relative;
    height: 260px;
    border-radius: var(--r-lg);
    background: var(--bg-page);
    box-shadow: inset 0 0 0 1px var(--hl);
    overflow: hidden;
  }
  .hub.few {
    height: 180px;
  }
  .me,
  .out {
    position: absolute;
    display: grid;
    translate: -50% -50%;
  }
  .me {
    left: 50%;
    top: 50%;
    border-radius: 50%;
  }
  .out {
    transition: opacity var(--d2) var(--ease);
  }
  .dim {
    opacity: 0.25;
  }
  .ic {
    display: grid;
    place-items: center;
    width: var(--s);
    height: var(--s);
    border-radius: var(--r-sm);
    background: var(--surface);
    box-shadow: inset 0 0 0 1px var(--hl);
    color: var(--t2);
  }
  .what {
    margin: 0 0 var(--s3);
    font-size: var(--t-sm);
    line-height: 1.45;
    color: var(--t2);
    text-wrap: pretty;
  }
  ul {
    display: grid;
    gap: 10px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: flex;
    align-items: center;
    gap: 12px;
    font-size: var(--t-sm);
  }
  li > span:nth-child(2) {
    flex: 1;
    display: grid;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  li b {
    font-weight: 600;
  }
  li small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
</style>
