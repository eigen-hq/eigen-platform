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
  import { phone } from "../phone.svelte";
  import Fence from "./Fence.svelte";
  import Tap from "./Tap.svelte";

  let { title, lines, wide = false, named = false }: { title: string; lines: (Line | false | null | undefined)[]; wide?: boolean; /** On a phone too its title stands above it: a page of several such lists. */ named?: boolean } = $props();
  const shown = $derived(lines.filter((l): l is Line => !!l));

  let open = $state("");
  const now = $derived(shown.find((l) => l.key === open && l.body));
  // A link to one of them, from the guide, another page or an agent.
  function asked() {
    const l = shown.find((x) => x.key === decodeURIComponent(location.hash.slice(1)));
    if (l?.body) {
      // The address goes before the sheet has its entry: closing steps back to this one, which would open it again.
      history.replaceState(history.state, "", location.pathname + location.search);
      open = l.key;
    } else if (l?.go) {
      history.replaceState(history.state, "", location.pathname);
      l.go();
    } else open = "";
  }
  onMount(() => {
    if (location.hash) asked();
  });
</script>

<svelte:window onhashchange={asked} />

{#snippet body(l: Line)}
  <Icon name={l.icon} size={17} /><b>{l.name}</b><span class={l.tone ?? ""}>{l.is}</span>
{/snippet}

{#if shown.length && phone.current}
  {#if named}<h2 class="above">{title}</h2>{/if}
  <div class="taplist">
    {#each shown as l (l.key)}<Tap icon={l.icon} name={l.name} is={l.is} tone={l.tone} href={l.href} onpress={l.body || l.go ? () => (l.body ? (open = l.key) : l.go?.()) : undefined} />{/each}
  </div>
{:else if shown.length}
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
  <Sheet title={now.name} icon={now.icon} wide={now.wide} mid={!now.wide} onclose={() => (open = "")}><div class="bare">{@render now.body?.()}</div></Sheet>
{/if}

<style>
  h2 {
    margin: 0 0 var(--s2);
    font-size: var(--t-lead);
    font-weight: 600;
    line-height: 1.3;
  }
  .above {
    margin: var(--s3) 4px -4px;
    font-size: var(--t-sm);
    color: var(--mute);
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
