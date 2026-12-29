<script lang="ts">
  // The way into an app as a path (E-1690): who may come, from where, under
  // which address, and the app at its end. Each station says how it stands
  // and opens where it is changed; where the way is shut, the line is.
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import Wires from "../../../ds/viz/Wires.svelte";
  import type { Fact } from "../../../ds/page/Facts.svelte";
  import { groupName } from "../../../lib/groupname";
  import type { AppPage } from "./page.svelte";

  let { s, from, address }: { s: AppPage; from?: Fact; address?: Fact } = $props();
  const app = $derived(s.app!);
  const who = $derived(app.owner ? (s.mine ? "Only you" : "Only its owner") : app.open ? "Everyone" : app.groups.length > 2 ? `${app.groups.length} groups` : app.groups.length ? app.groups.map((g) => groupName(g)).join(", ") : s.who);
  type Stop = { key: string; icon: IconName; name: string; is: string; go?: () => void; tone?: string };
  const stops = $derived<Stop[]>([
    { key: "who", icon: "team", name: "Who", is: who, go: s.admin && !app.owner ? () => s.show("access") : undefined },
    ...(from ? [{ ...from }] : []),
    ...(address ? [{ ...address }] : []),
  ]);
  const shut = $derived(!!app.cutOff || s.paused);
  const wires = $derived(stops.map((x, i) => ({ from: x.key, to: stops[i + 1]?.key ?? "app", state: shut ? ("cut" as const) : ("works" as const) })));
</script>

<div class="way" style:--n={stops.length}>
  <Wires {wires} mid />
  {#each stops as x (x.key)}
    <svelte:element this={x.go ? "button" : "div"} type={x.go ? "button" : undefined} role={x.go ? undefined : "group"} class="s" class:bad={x.tone === "bad"} data-at={x.key} onclick={x.go}>
      <Icon name={x.icon} size={20} /><span><small>{x.name}</small><b>{x.is}</b></span>
    </svelte:element>
  {/each}
  <span class="app" data-at="app"><AppIcon title={s.title} mark={s.mark} size={56} state={s.paused ? "sleep" : ""} /></span>
</div>

<style>
  .way {
    position: relative;
    display: grid;
    grid-template-columns: repeat(var(--n), minmax(0, 1fr)) auto;
    align-items: center;
    gap: clamp(24px, 5cqw, 88px);
    margin: var(--s4) 0;
  }
  .s {
    display: grid;
    grid-template-columns: 20px minmax(0, 1fr);
    align-items: center;
    gap: 14px;
    min-height: 68px;
    padding: 12px 18px;
    border-radius: var(--r-lg);
    background: var(--bg-page);
    color: inherit;
    text-align: left;
    transition: box-shadow var(--d1) var(--ease);
  }
  button.s:hover {
    box-shadow: inset 0 0 0 1px var(--hl3);
  }
  .s > :global(svg) {
    color: var(--mute);
  }
  .bad {
    box-shadow: inset 0 0 0 1.5px var(--bad);
  }
  small {
    display: block;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  b {
    display: block;
    font-size: var(--t-body);
    font-weight: 600;
    line-height: 1.3;
    overflow-wrap: anywhere;
  }
  .app {
    justify-self: end;
  }
  @container sec (max-width: 760px) {
    .way {
      grid-template-columns: minmax(0, 1fr);
      gap: 24px;
    }
    .app {
      justify-self: center;
    }
  }
</style>
