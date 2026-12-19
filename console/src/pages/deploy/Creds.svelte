<script lang="ts">
  // Values only the person knows (E-199): each goes through its own slot
  // into the cell and stays shut in there. Only the filled fields go, and
  // the fields empty after.
  import { moment } from "../../shell/moment.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Todo from "./Todo.svelte";

  type Key = { name: string; description?: string; set?: boolean; optional?: boolean };
  let { keys, question = "", busy, when, onenter, oncancel }: { keys: Key[]; question?: string; busy: boolean; when: string; /** Whether the cell took them. */ onenter: (values: Record<string, string>) => Promise<boolean>; /** Ends the start instead. */ oncancel?: () => void } = $props();
  const id = $props.id();
  const open = $derived(keys.filter((c) => !c.set && !c.optional));
  let values = $state<Record<string, string>>({});
  const filled = $derived(Object.fromEntries(Object.entries(values).filter(([, v]) => v)));
  async function enter(e: SubmitEvent) {
    e.preventDefault();
    if (!Object.keys(filled).length) return;
    if (!(await onenter(filled))) return;
    values = {};
    moment.show("happy", "Locked away in the cell.");
  }
</script>

<Todo {when} icon="key" question={question ? question : open.length ? `${open.length === 1 ? "One value" : `${open.length} values`} only you know` : "Its keys are in the cell"} sub={open.length ? `Once inside, nobody reads ${open.length === 1 ? "it" : "them"} back.` : ""}>
  <form {id} onsubmit={enter}>
    {#each keys as c (c.name)}
      <label class:set={c.set} class:typed={!!values[c.name]}>
        <span class="lo"><Icon name={c.set ? "lock" : "key"} size={18} /></span>
        <span class="cn"><b>{c.description || c.name}</b><small>{[c.description ? c.name : "", c.optional && !c.set ? "optional" : ""].filter(Boolean).join(" · ")}</small></span>
        <input type="password" autocomplete="off" spellcheck="false" aria-label={c.name} placeholder={c.set ? "••••••••" : "Paste it here"} bind:value={values[c.name]} />
      </label>
    {/each}
  </form>
  {#snippet buttons()}<button class="b p" type="submit" form={id} disabled={busy || !Object.keys(filled).length}>{keys.length === 1 ? "Save it" : "Save them"}</button>{#if oncancel}<button class="b" disabled={busy} onclick={oncancel}>Cancel start</button>{/if}{/snippet}
</Todo>

<style>
  form {
    display: grid;
    gap: 8px;
  }
  label {
    display: grid;
    grid-template-columns: 44px minmax(0, 1fr) minmax(0, 1.2fr);
    gap: 14px;
    align-items: center;
    padding: 10px 12px 10px 10px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .lo {
    display: grid;
    place-items: center;
    width: 44px;
    height: 44px;
    border-radius: 50%;
    border: 1.5px dashed var(--mute);
    color: var(--mute);
    transition: background var(--d1) var(--ease);
  }
  .set .lo,
  .typed .lo {
    border: 1.5px solid var(--ink);
    background: var(--ink);
    color: var(--bg-page);
  }
  .cn b {
    display: block;
    font-size: var(--t-sm);
    font-weight: 600;
    line-height: 1.35;
    overflow-wrap: anywhere;
  }
  .cn small {
    font-size: var(--t-cap);
    color: var(--mute);
    overflow-wrap: anywhere;
  }
  input {
    width: 100%;
    min-width: 0;
    height: 40px;
    padding: 0 14px;
    border: 0;
    border-radius: var(--r-sm);
    background: var(--surface);
    color: var(--ink);
    box-shadow: inset 0 0 0 1px var(--hl);
    font: inherit;
    font-size: var(--t-sm);
    outline: 0;
  }
  input:focus-visible {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  @container sec (max-width: 560px) {
    label {
      grid-template-columns: 44px minmax(0, 1fr);
    }
    input {
      grid-column: 1 / -1;
    }
  }
</style>
