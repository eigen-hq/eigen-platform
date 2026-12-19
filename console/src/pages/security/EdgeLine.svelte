<script lang="ts">
  // One app's thread across the edge (E-511, E-587): who comes in, through
  // what, and how far it goes out. Light runs where somebody comes or
  // something leaves; where the way out is closed it is still.
  import type { BApp } from "../../lib/boundary";
  import type { Mark } from "../../lib/logos";
  import { plural } from "../../lib/text";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Thread from "../../ds/viz/Thread.svelte";

  let { a, mark }: { a: BApp; mark?: Mark } = $props();
  const free = $derived(a.wayIn === "none" && !a.kind);
  const came = $derived(a.kind ? (a.ports.length ? plural(a.ports.length, "port") : "nobody") : free ? "Anyone with the link" : a.signedIn ? `${a.signedIn.length} of ${a.mayOpen.length} people` : plural(a.mayOpen.length, "person", "people"));
  const fresh = $derived(a.hosts.some((h) => h.new));
  const went = $derived(!a.internet ? "Nothing" : a.hosts.length ? plural(a.hosts.length, "place") : "Not used this week");
</script>

<div class="el" role="img" aria-label="In: {came}, {free ? 'without a sign-in' : 'with a sign-in'}. Out: {went}{fresh ? ', some new' : ''}.">
  <span class="n"><i class="o"><Icon name={free ? "globe" : "team"} size={20} /></i><b>{came}</b></span>
  <span class="l" class:warn={free}><Thread both size={48} state={free || a.signedIn?.length || a.ports.length ? "works" : "rest"} color={free ? "var(--warn)" : undefined} /><i class="k"><Icon name={free ? "out" : "lock"} size={14} /></i></span>
  <span class="n"><AppIcon title={a.title} {mark} size={48} /></span>
  <span class="l"><Thread dashed size={48} state={a.internet && a.hosts.length ? "works" : "rest"} color={fresh ? "var(--warn)" : undefined} />{#if !a.internet}<i class="k"><Icon name="x" size={14} /></i>{/if}</span>
  <span class="n" class:off={!a.internet}><i class="o" class:warn={fresh}><Icon name="net" size={20} /></i><b>{went}</b></span>
</div>

<style>
  .el {
    display: grid;
    grid-template-columns: minmax(72px, auto) minmax(24px, 1fr) auto minmax(24px, 1fr) minmax(72px, auto);
    align-items: start;
    gap: 0 8px;
    margin: var(--s3) 0 var(--s5);
  }
  .n {
    display: grid;
    justify-items: center;
    gap: 8px;
    text-align: center;
  }
  .n b {
    max-width: 110px;
    font-size: var(--t-cap);
    font-weight: 600;
  }
  .o {
    display: grid;
    place-items: center;
    width: 48px;
    height: 48px;
    border-radius: 50%;
    background: var(--bg-page);
  }
  .o.warn {
    background: color-mix(in oklab, var(--warn) 18%, var(--bg-page));
    box-shadow: inset 0 0 0 1px color-mix(in oklch, var(--warn) 60%, transparent), 0 0 20px color-mix(in oklch, var(--warn) 32%, transparent);
  }
  .off {
    opacity: 0.4;
  }
  .l {
    position: relative;
    height: 48px;
    display: flex;
  }
  .k {
    position: absolute;
    left: calc(50% - 14px);
    top: 10px;
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    border-radius: 50%;
    background: var(--bg-page);
    box-shadow: 0 0 0 3px var(--surface);
  }
  .warn .k {
    color: var(--warn-ink);
  }
</style>
