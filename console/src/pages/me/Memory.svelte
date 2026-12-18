<script lang="ts">
  // What the agents remember about the person (E-555): the notes themselves
  // in three groups, to pick up, correct or throw away. An admin writes a
  // new one on the empty slip that ends each group.
  import { api, must } from "../../lib/api/client";
  import { itemPath } from "../../lib/route";
  import { Word } from "../../lib/soul";
  import Failure from "../../lib/ui/Failure.svelte";
  import { correct, current, forget, restore, type Note } from "./notes";
  import Slip from "./Slip.svelte";

  let { notes, cell, lost, admin, username, put, onretry }: { /** The person's own. */ notes?: Note[]; /** The company's, for an admin. */ cell?: Note[]; lost: unknown; admin: boolean; username: string; /** A note that is new or changed. */ put: (n: Note) => void; onretry: () => void } = $props();

  // Three of each group show, the rest folds out.
  const FOLD = 3;
  let all = $state<Record<string, boolean>>({});

  // An admin also sees the company's words and rules.
  const GROUPS = [
    ["fact", "About you", "Something about me", "I decide on costs, Jonas on technology."],
    ["word", "Your words", "A word of ours", "The cloud means Files."],
    ["rule", "Your rules", "A rule", "Invoices always go to Lea."],
  ] as const;
  const shown = $derived(current([...(notes ?? []), ...(cell ?? []).filter((n) => n.scope.kind === "cell" && n.kind !== "fact")]));
  const live = $derived(shown.filter((n) => !n.retiredAt).length);
  // Kept as the person says it, no agent needed.
  const keep = async (kind: Note["kind"], text: string) => put(must(await api.POST("/v0/notes", { body: kind === "fact" ? { text, kind, person: true } : { text, kind } })));
</script>

<div class="dsec">
  {#if !notes}
    <Failure error={lost} doing="reading what I remember about you" {onretry} />
  {:else}
    <div class="ds-b first"><b>{live === 1 ? "One note" : live ? `${Word(live)} notes` : "Nothing yet"}</b></div>
    <div class="gs">
      {#each GROUPS as [k, title, label, hint] (k)}
        {@const list = shown.filter((n) => n.kind === k).sort((x, y) => Number(!!x.retiredAt) - Number(!!y.retiredAt))}
        <div class="g">
          <h3>{title}</h3>
          {#each all[k] ? list : list.slice(0, FOLD) as n (n.id)}
            <Slip {n} me={username} sign={n.scope.kind === "cell" ? "all" : "you"} href={n.task && admin ? itemPath("/agents", n.task) : undefined} onsave={admin ? (t) => correct(n, t).then(put) : undefined} onforget={() => forget(n).then(put)} onrestore={() => restore(n).then(put)} />
          {/each}
          {#if list.length > FOLD}<button type="button" class="lk fold" onclick={() => (all[k] = !all[k])}>{all[k] ? "Fewer" : `${list.length - FOLD} more ›`}</button>{/if}
          {#if admin}<Slip {label} {hint} onsave={(t) => keep(k, t)} />{:else if !list.length}<span class="none"></span>{/if}
        </div>
      {/each}
    </div>
  {/if}
</div>

<style>
  .gs {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: var(--s5) var(--s5);
    margin-top: var(--s4);
  }
  .g {
    display: grid;
    gap: 12px;
    align-content: start;
  }
  h3 {
    margin: 0;
    font-size: var(--t-sm);
    font-weight: 500;
    color: var(--mute);
  }
  .fold {
    justify-self: start;
    padding: 0;
    font-size: var(--t-sm) !important;
  }
  /* A group without a note yet. */
  .none {
    height: 64px;
    border-radius: 4px 12px 12px;
    border: 1.5px dashed var(--line);
  }
  @container sec (max-width: 619px) {
    .gs {
      grid-template-columns: minmax(0, 1fr);
    }
    .g {
      grid-template-columns: repeat(auto-fill, minmax(220px, 1fr));
    }
    h3 {
      grid-column: 1 / -1;
    }
  }
</style>
