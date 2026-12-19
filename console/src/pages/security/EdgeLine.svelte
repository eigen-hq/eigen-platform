<script lang="ts">
  // One app's line across the edge (E-511, E-577): who comes in, through
  // what, and how far it goes out. A door that is open to anyone stands
  // wide, a line that is cut ends at the wall.
  import type { BApp } from "../../lib/boundary";
  import type { Mark } from "../../lib/logos";
  import { plural } from "../../lib/text";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";

  let { a, mark }: { a: BApp; mark?: Mark } = $props();
  const free = $derived(a.wayIn === "none" && !a.kind);
  const came = $derived(a.kind ? (a.ports.length ? plural(a.ports.length, "port") : "nobody") : free ? "Anyone with the link" : a.signedIn ? `${a.signedIn.length} of ${a.mayOpen.length} people` : plural(a.mayOpen.length, "person", "people"));
  const fresh = $derived(a.hosts.some((h) => h.new));
  const went = $derived(!a.internet ? "Nothing" : a.hosts.length ? plural(a.hosts.length, "place") : "Not used this week");
</script>

<div class="el" role="img" aria-label="In: {came}, {free ? 'without a sign-in' : 'with a sign-in'}. Out: {went}{fresh ? ', some new' : ''}.">
  <span class="n"><i class="o"><Icon name={free ? "globe" : "team"} size={20} /></i><b>{came}</b></span>
  <span class="l" class:warn={free}><i class="k"><Icon name={free ? "out" : "lock"} size={14} /></i></span>
  <span class="n"><AppIcon title={a.title} {mark} size={48} /></span>
  <span class="l" class:warn={fresh} class:cut={!a.internet}>{#if !a.internet}<i class="k"><Icon name="x" size={14} /></i>{/if}</span>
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
    box-shadow: 0 0 0 2px var(--warn);
  }
  .off {
    opacity: 0.4;
  }
  .l {
    position: relative;
    height: 48px;
    display: grid;
    place-items: center;
  }
  .l::before {
    content: "";
    position: absolute;
    left: 0;
    right: 0;
    top: 23px;
    height: 2px;
    background: repeating-linear-gradient(90deg, var(--c, var(--ink)) 0 7px, transparent 7px 12px);
    background-size: 12px 2px;
  }
  .l.warn {
    --c: var(--warn);
  }
  .l.cut::before {
    right: 50%;
  }
  .k {
    position: relative;
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    border-radius: 50%;
    background: var(--surface);
    box-shadow: inset 0 0 0 2px var(--c, var(--ink));
  }
  @media (prefers-reduced-motion: no-preference) {
    .l:not(.cut)::before {
      animation: flow 0.9s linear infinite;
    }
    @keyframes flow {
      to {
        background-position-x: 12px;
      }
    }
  }
</style>
