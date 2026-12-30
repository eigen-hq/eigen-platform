<script lang="ts">
  // The nights one can go back to and where they are kept (E-1690, E-1831):
  // they lie on each other, the picked one on top with every app that is in
  // it. An app that is not in it leaves its outline. From there each copy
  // takes its way to the places, and each place holds the nights that arrived.
  import type { Snippet } from "svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import type { Mark } from "../../lib/logos";
  import { phone } from "../../ds/phone.svelte";
  import type { NightState } from "../../lib/nights";
  import { plural } from "../../lib/text";
  import DayMark from "../../ds/viz/DayMark.svelte";
  import Diorama from "../../ds/viz/Diorama.svelte";
  import Strands from "../../ds/viz/Strands.svelte";
  import type { Strand } from "../../ds/viz/strings";
  import { groundOf } from "../../ds/viz/tile";
  import { hue } from "../../ds/viz/Wires.svelte";
  import type { Spot } from "./Places.svelte";
  import { APP, NAME, nightsAt, on, sent } from "./nightplan";
  import type { How } from "./nights";

  type Kept = { name: string; title: string; mark?: Mark };
  let {
    nights,
    pick = $bindable(),
    kept,
    out,
    soon,
    title,
    said,
    places: all,
    trail,
    onadd,
    onapp,
  }: { nights: { at: number; state: NightState }[]; pick: number; /** The apps in the picked night's copy, and those that are not. */ kept: Kept[]; out: Kept[]; /** Those whose copy is still to come. */ soon: Kept[]; title: string; said: string; places: Spot[]; trail?: Snippet; /** For an admin: one more place. */ onadd?: () => void; /** For an admin: bring this app back. */ onapp?: (app: string) => void } = $props();

  // On a phone the places are lines under the picture.
  const small = $derived(phone.current);
  const places = $derived(small ? [] : all);
  const DEEP = $derived(small ? 5 : 7);
  const day = (t: number) => new Date(t).toLocaleDateString("en-GB", { weekday: "short", day: "numeric", month: small ? undefined : "short" });
  const how = (s: NightState): How => (s === "miss" ? "miss" : "ok");
  let wide = $state(0), hot = $state("");
  const from = $derived(Math.max(0, pick - DEEP + 1));
  const lying = $derived(nights.slice(from, pick + 1));
  const apps = $derived([...kept, ...out, ...soon]);
  const l = $derived(wide ? nightsAt({ apps: apps.length, tiers: lying.length, places: places.length, free: !!onadd && !small, narrow: small, wide, tallest: Math.min(720, Math.max(520, wide * 0.42)) }) : undefined);
  // What a place holds: every night that was over when its last good copy began.
  const last = $derived(nights.slice(-DEEP));
  const held = (p: Spot): How[] => last.map((n) => (p.until !== undefined && n.at > p.until ? "miss" : how(n.state)));
  const scene = $derived(l && { plan: l, nights: lying.map((n) => how(n.state)), keys: apps.map((a) => a.name), tints: [...kept.map((a) => groundOf(a.title, a.mark)), ...out.map(() => "out"), ...soon.map(() => "soon")], places: [...places.map(held), ...(onadd && !small ? [undefined] : [])] });
  const tops = $derived(l ? apps.map((a, i) => ({ key: a.name, size: l.tile, mark: a.mark, title: a.title, dim: i >= kept.length })) : []);
  const strands = $derived(l ? places.map((p, i): Strand => ({ id: p.key, d: sent(l, i), color: p.state === "failed" || p.state === "behind" ? "var(--warn)" : hue(i / Math.max(1, places.length - 1)), flow: p.state === "ok" ? 0.3 : p.state === "copying" ? 1 : 0, look: p.state === "failed" || p.state === "behind" ? "cut" : "lit" })) : []);
  const px = ([x, y]: [number, number]) => `left:${x.toFixed(1)}px;top:${y.toFixed(1)}px`;
  const tag = $derived.by(() => {
    // At rest the one that is missing says who it is.
    const rest = !hot && out.length > 0, i = rest ? kept.length : apps.findIndex((a) => a.name === hot);
    if (!l || i < 0) return undefined;
    const p = l.apps[i]!;
    return { at: px(on(l, p.x, (lying.length - 1) * l.step + l.thick + (rest ? 0 : APP + l.tile * 0.7), p.z + (rest ? l.tile * 0.8 : 0))), text: rest && out.length > 1 ? `${apps[i]!.title} and ${out.length - 1} more` : apps[i]!.title, warn: rest, off: rest ? "" : i < kept.length ? "" : i < kept.length + out.length ? "not in this copy" : "is still to come" };
  });
</script>

<div class="h"><DayMark state={nights[pick]?.state ?? "none"} p={pick / Math.max(1, nights.length - 1)} size={26} /><p><b>{title}</b><span>{said}</span></p>{@render trail?.()}<span class="step"><button type="button" class="b" aria-label="The night before" title="The night before" disabled={pick <= 0} onclick={() => pick--}><Icon name="back" size={14} /></button><button type="button" class="b on" aria-label="The next night" title="The next night" disabled={pick >= nights.length - 1} onclick={() => pick++}><Icon name="back" size={14} /></button></span></div>
<div class="pic" bind:clientWidth={wide} style:height="{l?.high ?? 480}px">
  {#if l && scene}
    <Strands {strands} width={wide} />
    <Diorama label="{plural(kept.length, 'app')} in this copy: {kept.map((a) => a.title).join(', ')}{out.length ? `. Not in it: ${out.map((a) => a.title).join(', ')}` : ''}" high={l.high - NAME} data={scene} kind="copies" {tops} firm lift={8} bind:hot onpick={(k) => kept.some((a) => a.name === k) && onapp?.(k)} />
    {#each lying as n, i (n.at)}
      <span class="day" class:now={from + i === pick} class:warn={n.state === "part" || n.state === "miss"} style={px(on(l, l.x + l.a / 2, i * l.step + l.thick / 2, l.z + l.b / 2))} aria-hidden="true">{day(n.at)}</span>
    {/each}
    {#each places as p, i (p.key)}
      {@const at = l.places[i]!}
      <button type="button" class="sp {p.state}" style={px(on(l, at.x + l.plate / 2 - 4, 0, at.z + l.plate / 2))} onclick={p.onpick} aria-label="{p.title}: {p.tag}. {p.note}" title={p.note} onpointerenter={() => (hot = `place/${i}`)} onpointerleave={() => (hot = "")}>
        <b>{p.title}</b><span><Icon name={p.state === "ok" ? "check" : p.state === "copying" ? "up" : "warn"} size={13} />{p.tag}</span>
      </button>
    {/each}
    {#if onadd && !small}
      {@const at = l.places[places.length]!}
      <button type="button" class="plus" style={px(on(l, at.x, 0, at.z))} tabindex="-1" aria-hidden="true" onclick={onadd}><Icon name="plus" size={20} /></button>
      <button type="button" class="sp" style={px(on(l, at.x + l.plate / 2 - 4, 0, at.z + l.plate / 2))} onclick={onadd}><b>{places.length ? "Add a place" : "Choose a place"}</b></button>
    {/if}
    {#if tag}<div class="tag" class:warn={tag.warn} style={tag.at}><b>{tag.text}</b>{#if tag.off}<small>{tag.off}</small>{/if}</div>{/if}
  {/if}
</div>

<style>
  .h {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 14px;
    margin-top: var(--s4);
  }
  .h p {
    flex: 1 1 200px;
    display: grid;
    gap: 2px;
    margin: 0;
  }
  .h b {
    font-size: var(--t-lead);
    font-weight: 600;
    letter-spacing: var(--tr-s);
  }
  .h p span {
    font-size: var(--t-sm);
    color: var(--t2);
  }
  .step {
    display: flex;
    gap: 4px;
  }
  .step button {
    width: 32px;
    padding: 0;
    justify-content: center;
  }
  .step button:disabled {
    opacity: 0.35;
  }
  @media (max-width: 720px) {
    .step {
      position: relative;
      z-index: 1;
      margin: 0 0 -40px auto;
    }
    .step button {
      width: 44px;
      height: 44px;
    }
  }
  .step .on {
    rotate: 180deg;
  }
  .pic {
    position: relative;
    margin-top: var(--s3);
  }
  .sp,
  .plus {
    position: absolute;
    padding: 0;
    border: 0;
    background: none;
    color: var(--ink);
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .day {
    position: absolute;
    pointer-events: none;
    translate: 10px -50%;
    font-size: var(--t-cap);
    line-height: 1.2;
    color: var(--t2);
    white-space: nowrap;
    font-variant-numeric: tabular-nums;
  }
  .day.now {
    color: var(--ink);
    font-weight: 600;
  }
  .day.warn {
    color: var(--warn-ink);
  }
  .sp {
    display: grid;
    gap: 2px;
    max-width: 150px;
    translate: 4px -14px;
    font-size: var(--t-cap);
  }
  .sp b {
    font-size: var(--t-sm);
    font-weight: 600;
    line-height: 1.25;
  }
  .sp:hover b {
    color: var(--link);
  }
  .sp span {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    color: var(--t2);
    font-variant-numeric: tabular-nums;
  }
  :is(.failed, .behind) span {
    color: var(--warn-ink);
    font-weight: 600;
  }
  .plus {
    display: grid;
    place-items: center;
    width: 44px;
    height: 44px;
    translate: -50% -50%;
    color: var(--t2);
  }
  .tag {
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
    translate: -50% -100%;
  }
  /* Below its outline, where no app stands. */
  .tag.warn {
    translate: -50% 0;
    background: var(--warn);
    color: #000;
  }
  .tag b {
    font-weight: 600;
  }
  .tag small {
    opacity: 0.7;
  }
</style>
