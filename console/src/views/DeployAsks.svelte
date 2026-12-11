<script lang="ts">
  // What a person's own app wants to reach outside its walls (E-491): one
  // sentence and a yes or no, before anything of it runs. With more than
  // one, each has its switch.
  import { andList, type Deploy } from "../lib/deploy";
  import Button from "../lib/ui/Button.svelte";
  import Flip from "../lib/ui/Flip.svelte";
  import Icon from "../lib/ui/Icon.svelte";

  type Ask = NonNullable<Deploy["asks"]>[number];
  let { asks, title, busy, ondecide }: { asks: Ask[]; title: string; busy: boolean; ondecide: (allow: string[], refuse: string[]) => void } = $props();

  let off = $state<string[]>([]);
  const keys = $derived(asks.map((a) => a.key));
  const yes = $derived(keys.filter((k) => !off.includes(k)));
</script>

<section class="now asks" aria-labelledby="h-allow">
  <span class="badge" aria-hidden="true"><Icon name="globe" size={18} stroke={2} /></span>
  <div class="body">
    <h2 id="h-allow">{title} wants to reach {andList(asks.map((a) => a.text))}</h2>
    <p>It runs in a sandbox and reaches nothing outside until you say so. Allow it when you know why it needs it; you change it on its page at any time.</p>
    {#if asks.length > 1}
      <ul>
        {#each asks as a (a.key)}
          {@const on = !off.includes(a.key)}
          <li>
            <span>{a.text[0]?.toUpperCase()}{a.text.slice(1)}</span>
            <Flip {on} label={a.text} onflip={() => (off = on ? [...off, a.key] : off.filter((k) => k !== a.key))} />
          </li>
        {/each}
      </ul>
    {/if}
    <div class="buttons">
      {#if yes.length}<Button size="lg" disabled={busy} onclick={() => ondecide(yes, off)}>{off.length ? "Allow these and install" : "Allow and install"}</Button>{/if}
      <Button kind="outline" size="lg" disabled={busy} onclick={() => ondecide([], keys)}>Install without</Button>
    </div>
  </div>
</section>

<style>
  .asks {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: 16px;
    margin-top: 24px;
    padding: 24px 26px;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-panel);
    background: var(--color-surface);
    box-shadow: var(--shadow-raised);
  }
  .badge {
    display: grid;
    place-items: center;
    width: 36px;
    height: 36px;
    border-radius: 10px;
    background: var(--color-track);
  }
  .body {
    display: grid;
    gap: 12px;
    min-width: 0;
  }
  h2 {
    margin: 0;
    font-size: 1.25rem;
    line-height: 1.35;
    overflow-wrap: anywhere;
  }
  p {
    margin: 0;
    max-width: 62ch;
    color: var(--color-muted);
  }
  ul {
    display: grid;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
    padding: 10px 0;
    border-top: 1px solid var(--color-line);
  }
  .buttons {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
    margin-top: 4px;
  }
  @media (max-width: 560px) {
    .asks {
      grid-template-columns: minmax(0, 1fr);
      padding: 20px;
    }
  }
</style>
