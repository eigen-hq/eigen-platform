<script lang="ts">
  // The one look before the install (E-222, E-355): who comes in through
  // which door, the app at its address, and what it keeps and uses, read
  // from the change the yes approves. What widens its reach is said in
  // words; everything else sits one tap deeper.
  import { grants } from "../../lib/change";
  import { mark, serviceKeys } from "../../lib/logos";
  import { serviceGroups } from "../../lib/deploy";
  import { groupNames } from "../../lib/groupname";
  import { ask } from "../../shell/ask.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Kit from "../../ds/viz/Kit.svelte";
  import Gets from "./Gets.svelte";
  import type { Install } from "./install.svelte";
  import { manifestThings } from "./kit";
  import Here from "./Here.svelte";
  import Limits from "./Limits.svelte";
  import Todo from "./Todo.svelte";

  let { s, when, cell, onservices }: { s: Install; when: string; cell: string; onservices: () => void } = $props();
  const d = $derived(s.d!);
  const takes = $derived(d.adapts?.take ? d.adapts.take.slice(0, 20) : "");
  const gets = $derived(s.approving ? grants(s.approving) : []);
  const m = $derived(manifestThings(s.approving?.replace ?? s.approving?.patch));
  const who = $derived(s.users.filter((u) => u.active && !u.machine && (!m.groups.length || u.groups.some((g) => m.groups.includes(g)))));
  const out = $derived(serviceGroups(d.services).out);
  let all = $state(false);
</script>

<Todo {when} question={s.own ? (takes ? `Take ${takes} with your changes?` : "Take your changed copy?") : d.start?.switch === "Now" ? `Take ${s.title} from its repository?` : s.update ? `Update ${s.title}?` : `Install ${s.title}?`} sub={s.update ? (s.approving?.reason ?? "") : ""}>
  {#if !s.own && s.approving}
    {#if !s.update}<Kit title={s.title} logo={s.logo} address="{m.subdomain || s.slug}.{cell}" people={who.map((u) => u.name || u.username)} who={groupNames(m.groups).join(", ") || "Everyone"} open={m.open} things={m.things} copied={m.things.length > 0} />{/if}
    {#each gets.filter((g) => g.warn) as g}<p class="wn"><Icon name="warn" size={16} />{g.text}</p>{/each}
    {#if out.length}
      <button type="button" class="out" onclick={onservices}>
        {#each out.slice(0, 5) as x (x.name)}<span class="gh"><AppIcon title={x.name} mark={mark(serviceKeys(x))} size={28} /></span>{/each}
        <span><b>Left out</b><small>{out.length === 1 ? out[0]!.name : `${out.length} services`}</small></span><span class="lk">Why ›</span>
      </button>
    {/if}
  {/if}
  {#if !s.update && !d.start?.follows}<Here ids={d.purpose?.capabilities.map((j) => j.capability) ?? []} text={d.input.url ?? d.proposedName ?? ""} except={d.start?.name ?? d.app} />{/if}
  <div class="ck">{#if d.malware}<Limits check={d.malware} />{/if}</div>
  {#snippet buttons()}
    <button class="b p" disabled={s.busy} onclick={s.install}>{d.start?.switch === "Now" ? "Switch" : s.update ? "Update" : "Install"}</button>
    {#if !d.start?.appUID}<button class="b" disabled={s.busy} onclick={() => (s.adjusting = true)}>Adjust</button>{/if}
    <span class="un"><Icon name="undo" size={14} />I undo it if it does not start</span>
    {#if gets.length && !s.own}<button class="b q" onclick={() => (all = true)}>All it gets ›</button>{:else if ask.can}<button class="b q" onclick={() => ask.open(`About ${s.update ? "updating" : "installing"} ${s.title}: `, s.title)}>Ask</button>{/if}
  {/snippet}
</Todo>

{#if all && s.approving}
  <Sheet title="All {s.title} gets" icon="apps" wide onclose={() => (all = false)}><Gets items={gets} /></Sheet>
{/if}

<style>
  .wn {
    display: grid;
    grid-template-columns: 20px minmax(0, 1fr);
    gap: 8px;
    align-items: start;
    margin: 0;
    padding: 12px 14px;
    border-radius: var(--r-md);
    background: color-mix(in oklch, var(--warn) 10%, transparent);
    font-size: var(--t-sm);
    font-weight: 500;
    line-height: 1.4;
  }
  .wn :global(svg) {
    color: var(--warn-ink);
  }
  .out {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 10px 14px;
    border: 0;
    border-radius: var(--r-md);
    background: color-mix(in oklch, var(--ink) 4%, transparent);
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .out:hover {
    background: var(--tint2);
  }
  .gh {
    opacity: 0.45;
  }
  .out b {
    display: block;
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .out small {
    font-size: var(--t-cap);
    color: var(--mute);
    overflow-wrap: anywhere;
  }
  .out .lk {
    margin-left: auto;
    font-size: var(--t-sm);
    white-space: nowrap;
  }
  .out > span:not(.gh, .lk) {
    min-width: 0;
  }
  .gh {
    flex: none;
  }
  .ck:empty {
    display: none;
  }
  .un {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    margin-left: 8px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
</style>
