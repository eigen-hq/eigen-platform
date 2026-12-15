<script lang="ts">
  // What colleagues ask for and only an admin decides (E-496, E-552), as the
  // artifact's "waits for you" row: who asks and for what, the app, who
  // gets in, and the yes right here. A no needs words the person reads; the
  // whole picture (what else does the job, what the agent found) opens one
  // click deeper.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { logoKeys, mark } from "../../lib/logos";
  import { project, question, yes, type Request } from "../../lib/request";
  import { initials } from "../../lib/team";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";

  let {
    requests,
    apps,
    nameFor,
    onlook,
    onchanged,
  }: { requests: Request[]; apps: components["schemas"]["App"][]; nameFor: (username: string) => string; onlook: (r: Request) => void; onchanged: () => Promise<void> } = $props();
  const who = (r: Request) => {
    const n = [...new Set(r.people.map((p) => nameFor(p.username)))];
    return n.length < 3 ? n.join(" and ") : `${n[0]} and ${n.length - 1} others`;
  };
  // The ways in as a switch while they fit one line, as the artifact draws it; else in words.
  const short = (r: Request) => (r.plan?.access ?? []).reduce((n, a) => n + a.says.length + 4, 0) <= 52;

  // Per request: who gets in (the recommended ways until the admin picks), and a no's reason.
  let picks = $state<Record<string, string[]>>({});
  let saying = $state<Record<string, string>>({});
  let busy = $state("");
  let failed = $state<Record<string, { error: unknown; again: () => void }>>({});
  let said = $state<Record<string, string>>({});

  const picked = (r: Request) => picks[r.id] ?? r.plan?.access.filter((a) => a.recommended).map((a) => a.id) ?? [];
  const toggle = (r: Request, id: string) => {
    const now = picked(r);
    picks[r.id] = id === "everyone" ? ["everyone"] : now.includes(id) ? now.filter((x) => x !== id) : [...now.filter((x) => x !== "everyone"), id];
  };
  const ready = (r: Request) => !!r.plan && !r.plan.reading && (!r.plan.access.length || picked(r).length > 0);
  const tile = (r: Request) => {
    const a = r.plan?.app ? apps.find((x) => x.name === r.plan!.app) : undefined;
    return mark(a ? logoKeys(a) : [r.plan?.app ?? project(r.product ?? r.title)]);
  };

  async function decide(r: Request, outcome: "yes" | "no") {
    busy = r.id;
    delete failed[r.id];
    try {
      const body =
        outcome === "yes"
          ? { outcome, ...(r.revision ? { revision: r.revision } : {}), ...(r.plan?.access.length ? { access: picked(r) } : {}) }
          : { outcome, text: (saying[r.id] ?? "").trim() };
      must(await api.POST("/v0/requests/{id}/decision", { params: { path: { id: r.id } }, body }));
      said[r.id] = outcome === "yes" ? `${who(r)} ${r.people.length > 1 ? "hear" : "hears"} it now, and I set it up.` : `Declined. ${who(r)} ${r.people.length > 1 ? "read" : "reads"} your reason.`;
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
  {@const same = r.same[0]}
  <div class="prow">
    <span class="fa">{initials(nameFor(first?.username ?? "?"))}</span>
    <span class="nm">{who(r)}<small>{question(r)}{first?.what ? ` “${first.what}”` : ""}</small></span>
    <span class="tr"><button class="lk" onclick={() => onlook(r)}>{ready(r) ? "Details" : r.plan?.reading ? "Still reading it" : r.plan ? "Pick who gets in" : "Pick what does it"} ›</button></span>
  </div>
  {#if said[r.id]}
    <p class="pline done" role="status"><Icon name="check" size={14} />{said[r.id]}</p>
  {:else if saying[r.id] !== undefined}
    <form class="pline" onsubmit={(e) => (e.preventDefault(), decide(r, "no"))}>
      <input bind:value={saying[r.id]} maxlength="1000" placeholder="Why not? {who(r)} will read it." aria-label="Why not" />
      <button type="button" class="b" onclick={() => delete saying[r.id]}>Not now</button>
      <button class="b p" disabled={busy === r.id || !saying[r.id]?.trim()}>Decline</button>
    </form>
  {:else}
    <div class="pline">
      {#if r.plan}<AppIcon title={r.plan.title} mark={tile(r)} size={26} />{/if}
      {#if r.plan && r.plan.access.length > 1 && short(r)}
        <span class="seg2" role="group" aria-label="Who gets in">
          {#each r.plan.access as a (a.id)}
            {@const on = picked(r).includes(a.id)}
            <button type="button" class:on aria-pressed={on} onclick={() => toggle(r, a.id)}>{a.says}</button>
          {/each}
        </span>
      {:else if r.plan?.access.length}
        <span class="ways">{r.plan.access.filter((a) => picked(r).includes(a.id)).map((a) => a.says).join(", ") || "nobody picked yet"}</span>
      {/if}
      {#if same}<span class="hint">{same.title} does this already</span>{/if}
      <span class="acts">
        <button class="b" disabled={busy === r.id} onclick={() => (saying[r.id] = "")}>No</button>
        {#if ready(r)}<button class="b p" disabled={busy === r.id} onclick={() => decide(r, "yes")}>{yes(r.plan)}</button>{/if}
      </span>
    </div>
  {/if}
  {#if failed[r.id]}<Failure error={failed[r.id]!.error} onretry={failed[r.id]!.again} />{/if}
{/each}

<style>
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
  .nm small {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
  }
  .tr .lk {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    font-size: var(--t-sm);
    white-space: nowrap;
  }
  .seg2 {
    flex-wrap: wrap;
    padding: 3px;
    background: var(--bg-page);
    font-size: var(--t-cap);
  }
  .seg2 button {
    border: 0;
    background: none;
    padding: 4px 12px;
    border-radius: var(--r-pill);
    color: var(--mute);
    font: inherit;
    cursor: pointer;
  }
  .seg2 button.on {
    background: var(--ink);
    color: var(--bg-page);
  }
  .ways {
    flex: 1 1 0;
    min-width: 0;
    font-size: var(--t-cap);
    color: var(--mute);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .hint {
    font-size: var(--t-cap);
    color: var(--warn);
    font-weight: 600;
  }
  .acts {
    display: flex;
    gap: 6px;
    margin-left: auto;
  }
  .pline input {
    flex: 1;
    min-width: 0;
    height: 32px;
    padding: 0 14px;
    border-radius: var(--r-pill);
    border: 1px solid var(--line);
    background: var(--bg-page);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-sm);
  }
  .done {
    margin: 0;
    font-size: var(--t-sm);
  }
</style>
