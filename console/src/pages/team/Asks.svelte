<script lang="ts">
  // What colleagues ask for and only an admin decides (E-496, E-552): the
  // question with the person's own words, who gets in, and the yes or the
  // no right here. A no and a question need words the person reads; the
  // whole picture (what else does the job, what the agent found) opens
  // one click deeper.
  import { api, must } from "../../lib/api/client";
  import { facts, names, question, yes, type Request } from "../../lib/request";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "../../ds/Icon.svelte";
  import { initials } from "../../lib/team";

  let { requests, onlook, onchanged }: { requests: Request[]; onlook: (r: Request) => void; onchanged: () => Promise<void> } = $props();

  // Per request: who gets in (the recommended ways until the admin picks), and a no's reason.
  let picks = $state<Record<string, string[]>>({});
  let saying = $state<Record<string, string>>({});
  let busy = $state("");
  let failed = $state<Record<string, { error: unknown; again: () => void }>>({});
  let said = $state<Record<string, string>>({});

  const picked = (r: Request) => picks[r.id] ?? r.plan?.access.filter((a) => a.recommended).map((a) => a.id) ?? [];
  const toggle = (r: Request, id: string) => {
    const now = picked(r);
    picks[r.id] = now.includes(id) ? now.filter((x) => x !== id) : [...now, id];
  };
  const ready = (r: Request) => !!r.plan && !r.plan.reading && (!r.plan.access.length || picked(r).length > 0);

  async function decide(r: Request, outcome: "yes" | "no") {
    busy = r.id;
    delete failed[r.id];
    try {
      const body =
        outcome === "yes"
          ? { outcome, ...(r.revision ? { revision: r.revision } : {}), ...(r.plan?.access.length ? { access: picked(r) } : {}) }
          : { outcome, text: (saying[r.id] ?? "").trim() };
      must(await api.POST("/v0/requests/{id}/decision", { params: { path: { id: r.id } }, body }));
      said[r.id] = outcome === "yes" ? `Done: ${names(r)} ${r.people.length > 1 ? "hear" : "hears"} it, and the platform sets it up now.` : `Declined. ${names(r)} ${r.people.length > 1 ? "read" : "reads"} your reason.`;
      delete saying[r.id];
      await onchanged();
    } catch (e) {
      failed[r.id] = { error: e, again: () => decide(r, outcome) };
      await onchanged(); // it may have changed since: show what it is now
    } finally {
      busy = "";
    }
  }
</script>

{#each requests as r (r.id)}
  {@const first = r.people[0]}
  <div class="rq">
    <div class="prow">
      <span class="fa">{initials(first?.username ?? "?")}</span>
      <span class="nm">{question(r)}<small>{names(r)}, {ago(first?.at)}{first?.what ? `: ${first.what}` : ""}</small></span>
    </div>
    {#if said[r.id]}
      <p class="said" role="status"><Icon name="check" size={14} />{said[r.id]}</p>
    {:else}
      {#if facts(r, r.plan).length}
        <p class="facts">{#each facts(r, r.plan) as f (f.text)}<span class:warn={f.warn}>{f.text}</span>{/each}</p>
      {/if}
      {#if r.plan && r.plan.access.length > 1}
        <div class="pline ways" role="group" aria-label="Who gets in">
          {#each r.plan.access as a (a.id)}
            {@const on = picked(r).includes(a.id)}
            <button type="button" class:on aria-pressed={on} onclick={() => toggle(r, a.id)}>{#if on}<Icon name="check" size={12} />{/if}{a.says}</button>
          {/each}
        </div>
      {/if}
      {#if saying[r.id] !== undefined}
        <form class="why" onsubmit={(e) => (e.preventDefault(), decide(r, "no"))}>
          <input bind:value={saying[r.id]} maxlength="1000" placeholder="Why not? {names(r)} will read it." aria-label="Why not" />
          <button class="b p sm" disabled={busy === r.id || !saying[r.id]?.trim()}>Decline</button>
          <button type="button" class="b sm" onclick={() => delete saying[r.id]}>Not now</button>
        </form>
      {:else}
        <div class="pact">
          {#if ready(r)}<button class="b p" disabled={busy === r.id} onclick={() => decide(r, "yes")}>{yes(r.plan)}</button>{/if}
          <button class="b" disabled={busy === r.id} onclick={() => (saying[r.id] = "")}>No</button>
          <button class="b q" onclick={() => onlook(r)}>{ready(r) ? "Look closer" : r.plan?.reading ? "Still reading it: look" : "Pick what does it"}</button>
        </div>
      {/if}
      {#if failed[r.id]}<Failure error={failed[r.id]!.error} onretry={failed[r.id]!.again} />{/if}
    {/if}
  </div>
{/each}

<style>
  .rq + .rq {
    margin-top: var(--s4);
    padding-top: var(--s4);
    border-top: 1px solid var(--hl);
  }
  .fa {
    width: 32px;
    height: 32px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--bg-page);
    font-size: var(--t-mark);
    font-weight: 600;
  }
  .prow .nm {
    font-size: var(--t-sm);
  }
  .facts {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 12px;
    margin: 0 0 8px 44px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .facts .warn {
    color: var(--bad);
  }
  .ways button {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    min-height: 28px;
    padding: 4px 12px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-cap);
    text-align: left;
    cursor: pointer;
  }
  .ways .on {
    background: var(--ink);
    color: var(--bg-page);
  }
  .pact,
  .why {
    padding-left: 44px;
  }
  .why {
    display: flex;
    gap: 6px;
    margin-top: 12px;
  }
  .why input {
    flex: 1;
    min-width: 0;
    height: 30px;
    padding: 0 12px;
    border-radius: var(--r-pill);
    border: 1px solid var(--line);
    background: var(--bg-page);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-sm);
  }
  .pact .b.q {
    margin-left: auto;
  }
  .said {
    display: flex;
    gap: 8px;
    align-items: baseline;
    margin: 0 0 0 44px;
    font-size: var(--t-sm);
  }
  @container sec (max-width: 480px) {
    .pact,
    .why,
    .facts,
    .said {
      padding-left: 0;
      margin-left: 0;
    }
  }
</style>
