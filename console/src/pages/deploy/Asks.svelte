<script lang="ts">
  // What a person's own app wants to reach outside its walls (E-491), as a
  // to-do: one question and a yes or no, before anything of it runs. With
  // more than one, each has its switch.
  import { onMount } from "svelte";
  import { api } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { andList, money, type Deploy } from "../../lib/deploy";
  import Switch from "./Switch.svelte";
  import Todo from "./Todo.svelte";

  type Ask = NonNullable<Deploy["asks"]>[number];
  // later says where the person changes it afterwards; "" says nothing.
  let { asks, title, busy, when = "", ondecide, later = "you change it on its page at any time" }: { asks: Ask[]; title: string; busy: boolean; when?: string; ondecide: (allow: string[], refuse: string[]) => void; later?: string } = $props();

  let off = $state<string[]>([]);
  // The AI models cost money: closed until an admin set a limit (E-492).
  let mine = $state<components["schemas"]["MyModels"]>();
  onMount(() => {
    if (asks.some((a) => a.key === "models"))
      api.GET("/v0/me/models").then(
        (r) => (mine = r.data),
        (e: unknown) => console.error("the AI limit did not load; the answer says the same when it refuses", e),
      );
  });
  const shut = (k: string) => k === "models" && !!mine?.closed;
  const keys = $derived(asks.map((a) => a.key));
  const yes = $derived(keys.filter((k) => !off.includes(k) && !shut(k)));
  const no = $derived(keys.filter((k) => !yes.includes(k)));
  const note = $derived(!keys.includes("models") || !mine ? "" : (mine.closed ?? `The models count toward your AI limit: ${money(mine.spent, mine.currency)} of ${money(mine.limit, mine.currency)} this month.`));
  const cap = (s: string) => (s[0]?.toUpperCase() ?? "") + s.slice(1);
</script>

<Todo {when} question="May {title} reach {andList(asks.map((a) => a.text.replace(/ \(.*\)$/, '')))}?" sub="It runs in a sandbox and reaches only its own data until you say so{later ? `; ${later}` : ''}.">
  {#if asks.length > 1 || note}
    <div class="ask">
      {#if asks.length > 1}
        {#each asks as a (a.key)}
          {@const on = yes.includes(a.key)}
          <div class="ar"><span>{cap(a.text)}</span><Switch {on} disabled={shut(a.key)} label={a.text} onflip={() => (off = on ? [...off, a.key] : off.filter((k) => k !== a.key))} /></div>
        {/each}
      {:else}
        <p class="why">{cap(asks[0]!.text)}</p>
      {/if}
      {#if note}<p class="why">{note}</p>{/if}
    </div>
  {:else if asks[0]?.text.includes("(")}
    <p class="why">{cap(asks[0].text)}</p>
  {/if}
  {#snippet buttons()}
    {#if yes.length}<button class="b p" disabled={busy} onclick={() => ondecide(yes, no)}>{no.length ? "Allow these" : "Yes"}</button>{/if}
    <button class="b" disabled={busy} onclick={() => ondecide([], keys)}>{yes.length ? "No" : "Install without"}</button>
  {/snippet}
</Todo>

<style>
  .ask {
    display: grid;
    gap: 2px;
  }
  .ar {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 6px 0;
    font-size: var(--t-sm);
  }
  .ar + .ar {
    border-top: 1px solid var(--hl);
  }
  .why {
    margin: 0;
    font-size: var(--t-sm);
    color: var(--t2);
    line-height: 1.4;
  }
</style>
