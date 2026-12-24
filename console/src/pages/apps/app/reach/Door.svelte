<script lang="ts" module>
  import type { Answer, Origin } from "./rules";
  export type Arrival = Origin & { answer?: Answer; was?: Answer };
  export type Passes = "in" | "sign" | "out";
  export const passes = (a: Answer): Passes => (!a.allow ? "out" : a.signIn ? "sign" : "in");
</script>

<script lang="ts">
  // The app's door (E-578, E-587): where visitors come from on the left, the
  // wall with a way through for each, the app behind it. Light goes through
  // where they get in, and ends at the wall where they stay out. A way that
  // a draft would change says what it was.
  import AppIcon from "../../../../ds/AppIcon.svelte";
  import Icon from "../../../../ds/Icon.svelte";
  import type { IconName } from "../../../../ds/icons";
  import Wires, { type Wire } from "../../../../ds/viz/Wires.svelte";
  import type { Mark } from "../../../../lib/logos";
  import { groupNames } from "../../../../lib/groupname";
  import { either } from "./rules";

  let { arrivals, app, part, names, picked, checked, onpick }: { arrivals: Arrival[]; app: { title: string; mark?: Mark }; part: string; names: Record<string, string>; picked: string; checked: boolean; onpick: (o: Origin) => void } = $props();

  const icons: Record<Origin["kind"], IconName> = { place: "home", country: "map", mesh: "lan", world: "globe" };
  const says = (a: Answer) => {
    if (!a.allow) return "stays out";
    if (!a.signIn) return a.check || checked ? "gets in after a check" : "gets in";
    const who = [...groupNames(a.groups ?? []), ...(a.people ?? []).map((p) => names[p] ?? p)];
    return who.length ? `only ${either(who)}, signed in` : "signs in first";
  };
  const wires = $derived(
    arrivals.flatMap((o, i): Wire[] => {
      if (!o.answer) return [];
      const out = !o.answer.allow;
      return [{ from: `o${i}`, to: `g${i}`, state: out ? "rest" : "works", dashed: out }, ...(out ? [] : [{ from: `g${i}`, to: "app" }])];
    }),
  );
</script>

<div class="door" role="group" aria-label="Who gets in to {app.title}">
  <Wires {wires} />
  <div class="ways">
    {#each arrivals as o, i (o.key)}
      {@const p = o.answer ? passes(o.answer) : ""}
      {@const turned = o.answer && o.was && says(o.was) !== says(o.answer)}
      <button type="button" class="w {p}" class:on={picked === o.key} class:turned style:--j={i} aria-pressed={picked === o.key} onclick={() => onpick(o)}>
        <span class="o" data-at="o{i}"><Icon name={icons[o.kind]} size={18} /><span><b>{o.title}</b><small>{o.answer ? says(o.answer) : "asking …"}{#if turned}<s>{says(o.was!)}</s>{/if}</small></span></span>
        <span class="g" data-at="g{i}" aria-hidden="true">{#if p === "in"}<Icon name="arrow" size={13} />{:else if p === "sign"}<Icon name="lock" size={13} />{:else if p === "out"}<Icon name="x" size={12} />{/if}</span>
      </button>
    {/each}
  </div>
  <div class="app" data-at="app"><AppIcon title={app.title} mark={app.mark} size={56} /><b>{app.title}</b>{#if part}<small>{part}</small>{/if}</div>
</div>

<style>
  .door {
    position: relative;
    display: grid;
    grid-template-columns: minmax(0, 1fr) 112px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    padding: var(--s3);
  }
  .ways {
    display: grid;
    position: relative;
  }
  /* The wall all ways meet, one line behind the gates. */
  .ways::before {
    content: "";
    position: absolute;
    right: 53px;
    top: 0;
    bottom: 0;
    width: 2px;
    background: linear-gradient(transparent, var(--hl3) 12%, var(--hl3) 88%, transparent);
    transform-origin: 50% 0;
    animation: growy 0.5s var(--ease) both;
  }
  .w {
    position: relative;
    display: grid;
    grid-template-columns: minmax(0, 1fr) 28px;
    align-items: center;
    min-height: 52px;
    padding: 0 40px 0 0;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .o {
    display: flex;
    align-items: center;
    gap: 12px;
    min-width: 0;
    padding: 6px 12px;
    justify-self: start;
    max-width: calc(100% - 24px);
    border-radius: var(--r-md);
    transition: background var(--d1) var(--ease);
  }
  .w:hover .o,
  .w.on .o {
    background: var(--surface);
  }
  .w.on .o {
    box-shadow: inset 0 0 0 1px var(--hl3);
  }
  .o > span {
    display: grid;
    min-width: 0;
  }
  .o :global(svg) {
    flex: none;
  }
  b {
    font-size: var(--t-sm);
    font-weight: 600;
    line-height: 1.35;
  }
  small {
    font-size: var(--t-cap);
    line-height: 1.35;
    color: var(--mute);
  }
  s {
    margin-left: 6px;
    opacity: 0.7;
  }
  .turned small {
    color: var(--ink);
    font-weight: 500;
  }
  .out b {
    color: var(--mute);
  }
  .g {
    position: relative;
    justify-self: center;
    width: 28px;
    height: 28px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--ink);
    color: var(--bg-page);
    box-shadow: 0 0 0 4px var(--bg-page);
    animation: pop 0.4s calc(0.45s + var(--j) * 60ms) var(--ease) both;
  }
  .sign .g {
    background: var(--bg-page);
    color: var(--ink);
    box-shadow: inset 0 0 0 1.5px var(--ink), 0 0 0 4px var(--bg-page);
  }
  .out .g,
  .w:not(.in, .sign, .out) .g {
    width: 20px;
    height: 20px;
    background: var(--hl3);
    color: var(--ink);
    box-shadow: none;
  }
  .app {
    display: grid;
    align-content: center;
    justify-items: center;
    gap: 4px;
    padding: var(--s3) 4px;
    border-radius: var(--r-md);
    background: var(--surface);
    text-align: center;
    min-width: 0;
  }
  .app b,
  .app small {
    max-width: 100%;
    overflow-wrap: anywhere;
  }
  .app b {
    margin-top: 6px;
  }
  @container sec (max-width: 460px) {
    .door {
      grid-template-columns: minmax(0, 1fr) 76px;
      padding: 8px;
    }
    .ways::before {
      right: 35px;
    }
    .w {
      padding-right: 22px;
    }
    .o {
      padding: 6px 8px;
      gap: 8px;
    }
    .app :global(.tile) {
      --ts: 44px !important;
    }
  }
</style>
