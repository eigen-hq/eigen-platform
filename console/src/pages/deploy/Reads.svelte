<script lang="ts" module>
  import type { Deploy } from "../../lib/deploy";

  export type Var = NonNullable<NonNullable<NonNullable<Deploy["detected"]>["scan"]>["variables"]>[number];
  // Variables in groups a person acts on: who fills each in.
  const GROUPS: { key: string; title: string; classes: Var["class"][] }[] = [
    { key: "enter", title: "You enter", classes: ["credential"] },
    { key: "made", title: "I make up", classes: ["secret"] },
    { key: "wired", title: "The cell fills in", classes: ["database", "cache", "bucket", "login", "mail", "url", "port"] },
    { key: "set", title: "Plain settings", classes: ["setting"] },
  ];
  export const byHand = (vars: Var[]) => GROUPS.map((x) => ({ ...x, vars: vars.filter((v) => x.classes.includes(v.class)) })).filter((x) => x.vars.length);
</script>

<script lang="ts">
  // Every value the app reads, a point each by who fills it in, and the
  // list under them (E-410, E-587).
  import { plural } from "../../lib/text";
  import Icon from "@cell/ui/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";

  let { vars, onfile, onclose }: { vars: Var[]; onfile: (path: string) => void; onclose: () => void } = $props();
  // Apart: what stands under "url" is never taken for a text that people read (i18n/find.ts).
  const WHERE = "address";
  const CLASS: Record<Var["class"], string> = { credential: "yours", secret: "made for it", database: "database", cache: "cache", bucket: "files", login: "sign-in", mail: "mail", url: WHERE, port: "port", setting: "setting" };
  const groups = $derived(byHand(vars));
  let only = $state("");
  let find = $state("");
  const listed = $derived(
    groups
      .filter((x) => !only || x.key === only)
      .map((x) => ({ ...x, vars: x.vars.filter((v) => !find.trim() || v.name.toLowerCase().includes(find.trim().toLowerCase())) }))
      .filter((x) => x.vars.length),
  );
</script>

<Sheet title={plural(vars.length, "setting")} icon="sliders" wide {onclose}>
  <div class="bar" role="group" aria-label="Who fills them in">
    {#each groups as x (x.key)}<button type="button" class="s-{x.key}" class:off={!!only && only !== x.key} aria-pressed={only === x.key} style:flex-grow={x.vars.length} onclick={() => (only = only === x.key ? "" : x.key)}><em>{#each x.vars as v (v.name)}<i></i>{/each}</em><b>{x.vars.length}</b><span>{x.title}</span></button>{/each}
  </div>
  <label class="find"><Icon name="search" size={14} /><input bind:value={find} placeholder="Find a name" aria-label="Find a value" autocomplete="off" spellcheck="false" /></label>
  {#each listed as x (x.key)}
    <h3><i class="s-{x.key}"></i>{x.title}</h3>
    {#each x.vars as v (v.name)}
      <div class="vr">
        <b>{v.name}</b>
        <span>{CLASS[v.class]}{v.required ? ", needed" : ""}{v.example ? ` · ${v.example}` : ""}</span>
        <span class="vf">{#each v.from ?? [] as f (f)}<button type="button" class="lk" onclick={() => onfile(f)}>{f.split("/").pop()}</button>{/each}</span>
      </div>
    {/each}
  {:else}
    <p>No value matches.</p>
  {/each}
</Sheet>

<style>
  .bar {
    display: flex;
    gap: var(--s4);
    margin-bottom: var(--s4);
  }
  .bar button {
    flex: 1 1 0;
    min-width: 74px;
    display: grid;
    align-content: end;
    justify-items: start;
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .bar .off {
    opacity: 0.35;
  }
  .bar em {
    display: flex;
    flex-wrap: wrap;
    gap: 5px;
    margin-bottom: 8px;
  }
  .bar i {
    width: 10px;
    height: 10px;
    border-radius: 50%;
    background: var(--c);
  }
  .bar b {
    font-size: var(--t-lead);
    font-weight: 600;
  }
  .bar span {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  h3 i {
    display: inline-block;
    width: 10px;
    height: 10px;
    margin-right: 8px;
    border-radius: 50%;
    background: var(--c);
  }
  .s-enter {
    --c: var(--ink);
  }
  .s-made {
    --c: color-mix(in oklch, var(--ink) 60%, transparent);
  }
  .s-wired {
    --c: color-mix(in oklch, var(--ink) 35%, transparent);
  }
  .s-set {
    --c: color-mix(in oklch, var(--ink) 18%, transparent);
  }
  :global(:root[data-lv]) .s-made {
    --c: var(--g2);
  }
  :global(:root[data-lv]) .s-wired {
    --c: var(--g1);
  }
  .find {
    display: flex;
    align-items: center;
    gap: 8px;
    height: 36px;
    padding: 0 14px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    color: var(--mute);
    box-shadow: inset 0 0 0 1px var(--edge);
  }
  .find:focus-within {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .find input {
    flex: 1;
    min-width: 0;
    border: 0;
    background: none;
    outline: 0;
    font: inherit;
    font-size: var(--t-sm);
    color: var(--ink);
  }
  h3 {
    margin: var(--s5) 0 var(--s1);
    font-size: var(--t-sm);
    font-weight: 600;
  }
  p {
    color: var(--mute);
    font-size: var(--t-sm);
  }
  .vr {
    display: grid;
    grid-template-columns: minmax(0, 1.2fr) minmax(0, 1fr) auto;
    gap: 8px 12px;
    align-items: baseline;
    padding: 8px 0;
    border-top: 1px solid var(--hl);
    font-size: var(--t-cap);
  }
  .vr b {
    font-family: "Geist Mono Variable", ui-monospace, monospace;
    font-weight: 500;
    overflow-wrap: anywhere;
  }
  .vr span {
    color: var(--mute);
    overflow-wrap: anywhere;
  }
  .vf {
    display: flex;
    gap: 8px;
  }
  button.lk {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    cursor: pointer;
  }
  @media (max-width: 560px) {
    .vr {
      grid-template-columns: minmax(0, 1fr);
      gap: 2px;
    }
    .bar {
      flex-wrap: wrap;
    }
  }
</style>
