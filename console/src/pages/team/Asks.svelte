<script lang="ts">
  // What colleagues ask for and only an admin decides (E-496, E-577): the
  // person, a line, the thing they want, and the yes right there. A tap on
  // the picture opens the whole request; a no needs words the person reads.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { logoKeys, mark } from "../../lib/logos";
  import { project, yes, type Request } from "../../lib/request";
  import { initials } from "../../lib/team";
  import Failure from "../../lib/ui/Failure.svelte";
  import { moment } from "../../shell/moment.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";

  let {
    requests,
    apps,
    nameFor,
    onlook,
    onchanged,
  }: { requests: Request[]; apps: components["schemas"]["App"][]; nameFor: (username: string) => string; onlook: (r: Request) => void; onchanged: () => Promise<void> } = $props();
  const who = (r: Request) => [...new Set(r.people.map((p) => nameFor(p.username).split(/\s+/)[0]!))].join(" and ");

  let saying = $state<Record<string, string>>({});
  let busy = $state("");
  let failed = $state<Record<string, { error: unknown; again: () => void }>>({});
  let said = $state<Record<string, string>>({});

  // A yes here lets in whom the platform recommends; other ways in are in the request itself.
  const ways = (r: Request) => r.plan?.access.filter((a) => a.recommended) ?? [];
  const ready = (r: Request) => !!r.plan && !r.plan.reading && (!r.plan.access.length || ways(r).length > 0);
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
          ? { outcome, ...(r.revision ? { revision: r.revision } : {}), ...(r.plan?.access.length ? { access: ways(r).map((a) => a.id) } : {}) }
          : { outcome, text: (saying[r.id] ?? "").trim() };
      must(await api.POST("/v0/requests/{id}/decision", { params: { path: { id: r.id } }, body }));
      said[r.id] = outcome === "yes" ? `${who(r)} ${r.people.length > 1 ? "hear" : "hears"} it now. I set it up.` : `${who(r)} ${r.people.length > 1 ? "read" : "reads"} your reason.`;
      delete saying[r.id];
      if (outcome === "yes") moment.show("happy", `${r.plan?.title ?? r.title} is on its way`);
      await onchanged();
    } catch (e) {
      failed[r.id] = { error: e, again: () => decide(r, outcome) };
      moment.show("sorry");
      await onchanged(); // it may have changed since: show what it is now
    } finally {
      busy = "";
    }
  }
</script>

<ul>
  {#each requests as r, i (r.id)}
    <li style:--i={i}>
      <button type="button" class="pic" onclick={() => onlook(r)} aria-label="{who(r)}: {r.plan?.title ?? r.title}. Look at the request">
        <span class="fs">{#each r.people.slice(0, 3) as p (p.request)}<i class="fa">{initials(nameFor(p.username))}</i>{/each}</span>
        <span class="wr"><i><Icon name={r.kind === "access" ? "key" : r.kind === "share" ? "team" : "plus"} size={14} /></i></span>
        {#if r.plan}<AppIcon title={r.plan.title} mark={tile(r)} size={52} />{:else}<span class="q"><Icon name="search" size={20} /></span>{/if}
      </button>
      <b>{who(r)} {r.kind === "access" ? "into" : r.kind === "share" ? "shares" : r.people.length > 1 ? "want" : "wants"} {r.plan?.title ?? r.title}</b>
      {#if r.people[0]?.what}<q>{r.people[0].what}</q>{/if}
      {#if r.same[0]}<small class="hint">{r.same[0].title} does this already</small>{/if}
      {#if said[r.id]}
        <p class="done" role="status"><Icon name="check" size={14} />{said[r.id]}</p>
      {:else if saying[r.id] !== undefined}
        <form onsubmit={(e) => (e.preventDefault(), decide(r, "no"))}>
          <input bind:value={saying[r.id]} maxlength="1000" placeholder="Why not?" aria-label="Why not? {who(r)} will read it" />
          <span class="acts"><button class="b p" disabled={busy === r.id || !saying[r.id]?.trim()}>Decline</button><button type="button" class="b" onclick={() => delete saying[r.id]}>Not now</button></span>
        </form>
      {:else}
        <span class="acts">
          {#if ready(r)}<button class="b p" disabled={busy === r.id} onclick={() => decide(r, "yes")}>{yes(r.plan)}</button>{:else}<button class="b p" onclick={() => onlook(r)}>{r.plan?.reading ? "Still reading it" : r.plan ? "Pick who gets in" : "Pick what does it"}</button>{/if}
          <button class="b" disabled={busy === r.id} onclick={() => (saying[r.id] = "")}>No</button>
        </span>
      {/if}
      {#if failed[r.id]}<Failure error={failed[r.id]!.error} onretry={failed[r.id]!.again} />{/if}
    </li>
  {/each}
</ul>

<style>
  ul {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 230px), 1fr));
    gap: var(--s3);
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 6px;
    padding: var(--s5) var(--s4) var(--s4);
    border-radius: var(--r-lg);
    background: var(--bg-page);
    text-align: center;
    min-width: 0;
    animation: rise 0.4s calc(var(--i) * 60ms) var(--ease) both;
  }
  .pic {
    display: grid;
    grid-template-columns: auto 64px auto;
    align-items: center;
    gap: 8px;
    margin-bottom: 8px;
    padding: 4px 8px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    color: inherit;
    font: inherit;
    cursor: pointer;
  }
  .pic:hover,
  .pic:focus-visible {
    background: var(--tint-ink);
    outline: 0;
  }
  .fs {
    display: flex;
  }
  .fa {
    display: grid;
    place-items: center;
    width: 52px;
    height: 52px;
    border-radius: 50%;
    background: color-mix(in oklch, var(--ink) 12%, var(--bg-page));
    font-style: normal;
    font-size: var(--t-body);
    font-weight: 600;
    box-shadow: 0 0 0 2px var(--bg-page);
  }
  .fa + .fa {
    margin-left: -18px;
  }
  /* Wanted, not there yet: the line waits for the yes. */
  .wr {
    position: relative;
    display: grid;
    place-items: center;
    height: 28px;
  }
  .wr::before {
    content: "";
    position: absolute;
    inset: 13px 0 auto;
    height: 2px;
    background: repeating-linear-gradient(90deg, var(--mute) 0 5px, transparent 5px 10px);
  }
  .wr i {
    position: relative;
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    border-radius: 50%;
    background: var(--surface);
    box-shadow: 0 0 0 4px var(--bg-page);
  }
  .q {
    display: grid;
    place-items: center;
    width: 52px;
    height: 52px;
    border-radius: 12px;
    border: 2px dashed var(--line);
    color: var(--mute);
  }
  li > b {
    font-size: var(--t-body);
    font-weight: 600;
    letter-spacing: var(--tr-s);
    text-wrap: balance;
  }
  q {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
    font-size: var(--t-sm);
    color: var(--mute);
    overflow-wrap: anywhere;
  }
  .hint {
    font-size: var(--t-cap);
    font-weight: 600;
    color: var(--warn);
  }
  .acts {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 6px;
    margin-top: auto;
    padding-top: 10px;
  }
  .acts .b:not(.p) {
    background: var(--tint2);
  }
  form {
    display: grid;
    width: 100%;
    margin-top: auto;
  }
  input {
    height: 36px;
    padding: 0 14px;
    border-radius: var(--r-pill);
    border: 1px solid var(--line);
    background: var(--surface);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-sm);
    min-width: 0;
  }
  .done {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: auto 0 0;
    padding-top: 10px;
    font-size: var(--t-sm);
  }
</style>
