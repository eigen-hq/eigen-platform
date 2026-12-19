<script lang="ts">
  // What a person's own app wants to reach outside its walls (E-491): the app
  // in its closed box, a line to each thing it asked for with the switch in
  // it, and one yes or no before anything of it runs.
  import { onMount } from "svelte";
  import { api } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { andList, money, type Deploy } from "../../lib/deploy";
  import { logoKeys, mark } from "../../lib/logos";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import type { IconName } from "../../ds/icons";
  import Switch from "./Switch.svelte";
  import Todo from "./Todo.svelte";

  type Ask = NonNullable<Deploy["asks"]>[number];
  // later says where the person changes it afterwards; "" says nothing.
  let { asks, title, busy, when = "", ondecide, later = "You change it on its page at any time" }: { asks: Ask[]; title: string; busy: boolean; when?: string; ondecide: (allow: string[], refuse: string[]) => void; later?: string } = $props();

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
  const note = $derived(!keys.includes("models") || !mine ? "" : (mine.closed ?? `${money(mine.spent, mine.currency)} of your ${money(mine.limit, mine.currency)} this month`));
  // The thing it wants to reach without the words it adds about itself.
  const what = (a: Ask) => a.text.replace(/ \(.*\)$/, "").replace(/^the /, "");
  const why = (a: Ask) => /\((?:it says: )?"?(.*?)"?\)$/.exec(a.text)?.[1] ?? "";
  const cap = (s: string) => (s[0]?.toUpperCase() ?? "") + s.slice(1);
  const icon = (k: string): IconName => (k === "internet" ? "globe" : k === "models" ? "spark" : "net");
</script>

<Todo {when} question="May {title} reach {andList(asks.map((a) => a.text.replace(/ \(.*\)$/, '')))}?" sub={later ? cap(`${later}.`) : ""}>
  <div class="box">
    <span class="app"><AppIcon {title} mark={mark(logoKeys({ name: title }))} size={64} /></span>
    <ul>
      {#each asks as a (a.key)}
        {@const on = yes.includes(a.key)}
        <li class:on>
          <span class="wire"><Switch {on} disabled={shut(a.key)} label={a.text} onflip={() => (off = on ? [...off, a.key] : off.filter((k) => k !== a.key))} /></span>
          <span class="ti"><Icon name={icon(a.key)} size={20} /></span>
          <span class="tx"><b>{cap(what(a))}</b>{#if why(a)}<small>"{why(a)}"</small>{/if}{#if a.key === "models" && note}<small>{note}</small>{/if}</span>
        </li>
      {/each}
    </ul>
  </div>
  {#snippet buttons()}
    {#if yes.length}<button class="b p" disabled={busy} onclick={() => ondecide(yes, no)}>{no.length ? "Allow these" : "Yes"}</button>{/if}
    <button class="b" class:p={!yes.length} disabled={busy} onclick={() => ondecide([], keys)}>{yes.length ? "No" : "Install without"}</button>
  {/snippet}
</Todo>

<style>
  .box {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    align-items: center;
    padding: var(--s5);
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  /* The sandbox: closed until the person opens a line out of it. */
  .app {
    display: grid;
    place-items: center;
    padding: 14px;
    border-radius: var(--r-md);
    border: 1.5px dashed var(--mute);
  }
  ul {
    display: grid;
    gap: var(--s3);
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: grid;
    grid-template-columns: minmax(72px, 160px) 44px minmax(0, 1fr);
    gap: 12px;
    align-items: center;
  }
  .wire {
    position: relative;
    display: grid;
    place-items: center;
    height: 44px;
  }
  .wire::before {
    content: "";
    position: absolute;
    inset: 50% 0 auto;
    height: 2px;
    background: repeating-linear-gradient(90deg, var(--line) 0 5px, transparent 5px 11px);
  }
  .on .wire::before {
    background: var(--ink);
  }
  .wire :global(.sw) {
    position: relative;
    box-shadow: 0 0 0 5px var(--bg-page);
  }
  .ti {
    display: grid;
    place-items: center;
    width: 44px;
    height: 44px;
    border-radius: 50%;
    box-shadow: inset 0 0 0 1.5px var(--line);
    color: var(--mute);
  }
  .on .ti {
    background: var(--ink);
    color: var(--bg-page);
    box-shadow: none;
  }
  .tx b {
    display: block;
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .tx small {
    display: block;
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
    overflow-wrap: anywhere;
  }
  @container sec (max-width: 560px) {
    .box {
      padding: var(--s4);
    }
    .app {
      padding: 8px;
    }
    .app :global(.tile) {
      --ts: 44px !important;
    }
    li {
      grid-template-columns: 52px 36px minmax(0, 1fr);
      gap: 8px;
    }
    .ti {
      width: 36px;
      height: 36px;
    }
  }
</style>
