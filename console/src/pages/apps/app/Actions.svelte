<script lang="ts">
  // The actions marked on the use charts (E-311), newest first, each with
  // the same mark as on the charts. For admins each opens what it did to
  // the figures; auditors read the record alone (opens false).
  import type { components } from "../../../lib/api/schema";
  import { failed, Who } from "../../../lib/audit";
  import { targetWord } from "../../../lib/auditview";
  import { deedLine } from "../../../lib/deed";
  import { clock24, dayIn } from "../../../lib/time";
  import Row from "../../../ds/page/Row.svelte";
  import Impact from "./Impact.svelte";

  type Action = components["schemas"]["Action"];
  let { actions, target, opens = true }: { actions: Action[]; target: string; opens?: boolean } = $props();

  const LIMIT = 6;
  let all = $state(false);
  let open = $state<string | null>(null);
  const newest = $derived([...actions].reverse());
  const shown = $derived(all ? newest : newest.slice(0, LIMIT));
  const end = (a: Action) => (a.outcome === "failed" ? ", did not go through" : a.outcome === "rolledBack" ? ", rolled back" : "");
</script>

{#if actions.length}
  <h3 class="ax-h">What was done in this span</h3>
  <div class="ax-card">
    {#each shown as a (a.id)}
      <Row title={deedLine(a, (t) => (t === target ? "the app" : targetWord(t)))} note="{Who(a)}, {dayIn(a.startedAt)} {clock24(a.startedAt)}{end(a)}">
        {#snippet lead()}<span class="ac-l" aria-hidden="true"><i class:agent={a.actorKind === "agent"} class:bad={failed(a)}></i></span>{/snippet}
        {#snippet trail()}{#if opens}<button class="lk" aria-expanded={open === a.id} onclick={() => (open = open === a.id ? null : a.id)}>{open === a.id ? "Close" : "What it did ›"}</button>{/if}{/snippet}
      </Row>
    {/each}
  </div>
  {#if newest.length > LIMIT}<p class="ax-note"><button class="lk" onclick={() => (all = !all)}>{all ? "Fewer" : `All ${newest.length}`}</button></p>{/if}
  {#if open}<Impact id={open} {target} onpick={(id) => (open = id)} onclose={() => (open = null)} />{/if}
{/if}

<style>
  /* The mark the charts draw for it: an agent's in its color, a failed one as needing a look. */
  .ac-l {
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
  }
  .ac-l i {
    width: 9px;
    height: 9px;
    border-radius: 2px;
    transform: rotate(45deg);
    background: var(--ink);
  }
  .ac-l i.agent {
    background: var(--grad);
  }
  .ac-l i.bad {
    background: var(--warn);
  }
</style>
