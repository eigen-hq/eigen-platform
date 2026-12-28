<script lang="ts" module>
  import type { Snippet } from "svelte";
  import type { IconName } from "@cell/ui/icons";
  /** One thing somebody looks up or sets now and then: how it stands, and where it is changed. */
  export type Line = {
    /** Also its address on the page: /security#gates opens it. */
    key: string;
    icon: IconName;
    name: string;
    /** How it stands, in a few words. */
    is: string;
    tone?: "bad" | "warn";
    /** What one press opens over the page: the same section a page would show. */
    body?: Snippet;
    wide?: boolean;
    /** Or where it leads instead. */
    href?: string;
    go?: () => void;
  };
</script>

<script lang="ts">
  // The rest of a page (E-1610, as on an app's page, E-1341): each line says
  // how it stands, so most looks need no press, and one press opens it.
  import { onMount } from "svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Sheet from "../Sheet.svelte";
  import Fence from "./Fence.svelte";

  let { title, lines, wide = false }: { title: string; lines: (Line | false | null | undefined)[]; wide?: boolean } = $props();
  const shown = $derived(lines.filter((l): l is Line => !!l));

  let open = $state("");
  const now = $derived(shown.find((l) => l.key === open && l.body));
  // A link to one of them, from the guide, another page or an agent.
  const asked = () => (open = decodeURIComponent(location.hash.slice(1)));
  onMount(() => {
    if (location.hash) asked();
  });
  function close() {
    if (location.hash === `#${open}`) history.replaceState(history.state, "", location.pathname);
    open = "";
  }
</script>

<svelte:window onhashchange={asked} />

{#snippet body(l: Line)}
  <Icon name={l.icon} size={17} /><b>{l.name}</b><span class={l.tone ?? ""}>{l.is}</span>
{/snippet}

{#if shown.length}
  <section class="dsec more" class:wide>
    <Fence>
      <h2>{title}</h2>
      <div class="ls" class:two={wide && shown.length > 3}>
        {#each shown as l (l.key)}
          {#if l.href}<a class="l" href={l.href}>{@render body(l)}<i aria-hidden="true">›</i></a>
          {:else if l.body || l.go}<button type="button" class="l" onclick={() => (l.body ? (open = l.key) : l.go?.())}>{@render body(l)}<i aria-hidden="true">›</i></button>
          {:else}<div class="l">{@render body(l)}<i></i></div>{/if}
        {/each}
      </div>
    </Fence>
  </section>
{/if}

{#if now}
  <Sheet title={now.name} icon={now.icon} wide={now.wide} mid={!now.wide} onclose={close}><div class="in">{@render now.body?.()}</div></Sheet>
{/if}

<style>
  h2 {
    margin: 0 0 var(--s2);
    font-size: var(--t-lead);
    font-weight: 600;
    line-height: 1.3;
  }
  .l {
    display: grid;
    grid-template-columns: 17px auto minmax(0, 1fr) 8px;
    align-items: center;
    gap: 12px;
    width: calc(100% + 16px);
    min-height: 40px;
    margin: 0 -8px;
    padding: 8px;
    border-radius: var(--r-md);
    background: none;
    color: inherit;
    font-size: var(--t-sm);
    line-height: 1.35;
    text-align: left;
    text-decoration: none;
    transition: background var(--d1) var(--ease);
  }
  a.l:hover,
  button.l:hover {
    background: var(--tint-ink);
  }
  .l > :global(svg) {
    color: var(--mute);
  }
  b {
    font-weight: 500;
  }
  span {
    text-align: right;
    color: var(--mute);
    overflow-wrap: anywhere;
  }
  span.bad {
    color: var(--bad);
    font-weight: 500;
  }
  span.warn {
    color: var(--ink);
    font-weight: 500;
  }
  i {
    font-style: normal;
    color: var(--mute);
  }
  /* In the sheet a section is no card of its own, and the sheet's title is its title. */
  .in {
    display: grid;
    gap: var(--s5);
  }
  .in :global(.dsec) {
    padding: 0;
    border-radius: 0;
    background: none;
    box-shadow: none;
  }
  .in :global(.dsec > .ch > .ct) {
    display: none;
  }
  .in :global(.dsec > .ch) {
    float: right;
    min-height: 0;
    margin-left: var(--s3);
  }
  .in :global(.dsec > .ds-b) {
    margin-top: 0;
  }
  @container sec (min-width: 700px) {
    .two {
      display: grid;
      grid-template-columns: repeat(2, minmax(0, 1fr));
      column-gap: var(--s8);
    }
  }
  @media (pointer: coarse) {
    .l {
      min-height: 44px;
    }
  }
</style>
