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
  // The rest of a page (E-1610, as on an app's page, E-1341): each tile says
  // how it stands, so most looks need no press, and one press opens it.
  import { onMount } from "svelte";
  import Sheet from "../Sheet.svelte";
  import { phone } from "../phone.svelte";
  import Facts from "./Facts.svelte";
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

{#if shown.length && phone.current}
  {#if named}<h2 class="above">{title}</h2>{/if}
  <div class="taplist">
    {#each shown as l (l.key)}<Tap icon={l.icon} name={l.name} is={l.is} tone={l.tone} href={l.href} onpress={l.body || l.go ? () => (l.body ? (open = l.key) : l.go?.()) : undefined} />{/each}
  </div>
{:else if shown.length}
  <section class="dsec more" class:wide>
    <Fence>
      <h2>{title}</h2>
      <Facts facts={shown.map((l) => ({ ...l, go: l.body ? () => (open = l.key) : l.go }))} narrow={!wide} />
    </Fence>
  </section>
{/if}

{#if now}
  <Sheet title={now.name} icon={now.icon} wide={now.wide} mid={!now.wide} onclose={() => (open = "")}><div class="bare">{@render now.body?.()}</div></Sheet>
{/if}

<style>
  h2 {
    margin: 0 0 var(--s3);
    font-size: var(--t-lead);
    font-weight: 600;
    line-height: 1.3;
  }
  .above {
    margin: var(--s3) 4px -4px;
    font-size: var(--t-sm);
    color: var(--mute);
  }
</style>
