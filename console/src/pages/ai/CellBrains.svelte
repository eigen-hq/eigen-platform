<script lang="ts">
  // The models the cell runs itself (E-230), one click deeper on the AI
  // page: each with its copies and who asks for it, what memory the
  // machines have for more (E-281), and what adds or changes one: picked from
  // the ones that work here, or by its link (E-1560).
  import { api, applied, must } from "../../lib/api/client";
  import { upToDate } from "../../lib/visit.svelte";
  import type { components } from "../../lib/api/schema";
  import { bytes } from "../../lib/change";
  import { newest, STALE } from "@cell/ui/newest";
  import { quantity } from "../../lib/text";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Ghost from "../../ds/page/Ghost.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import Bar from "../../ds/viz/Bar.svelte";
  import { cap, keepEscape, pretty } from "./words";
  import Notice from "../../lib/ui/Notice.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import { mark } from "../../lib/logos";
  import { modelLogo } from "../../lib/aimodels";
  import OpenModels from "./OpenModels.svelte";
  import { runModel, thinkWith } from "./openmodels";

  type CellModel = components["schemas"]["CellModel"];
  type Room = components["schemas"]["ModelRoom"];
  let { apps, onclose }: { apps: components["schemas"]["App"][]; onclose: () => void } = $props();

  let list = $state<CellModel[] | null>(null);
  let room = $state<Room | null>(null);
  let failed = $state<unknown>(null);
  const guard = newest();
  async function load() {
    try {
      const answer = await guard(Promise.all([api.GET("/v0/models/cell"), api.GET("/v0/models/room")]));
      if (answer === STALE) return;
      list = must(answer[0]);
      room = must(answer[1]);
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  upToDate(load, { every: 10000 });
  const title = (a: string) => apps.find((x) => x.name === a)?.title || a;
  const usedBy = (m: CellModel) => [...m.apps.map(title), ...m.agents.map((a) => `${cap(a)} agent`)];
  const how = (m: CellModel): [string, "" | "warn" | "off"] => (m.replicas === 0 ? ["Stopped", "off"] : m.ready >= m.replicas ? ["Answers", ""] : m.problem ? ["Stopped by itself", "warn"] : m.room || m.waiting ? ["Waits for room", "warn"] : ["Starting", "warn"]);

  // Add or change one; nothing is refused for lack of hardware, a copy no
  // machine can take waits and says why.
  let form = $state<{ name: string; file: string; memory: string; replicas: number | null } | null>(null);
  let adding = $state(false);
  let picked = $state<components["schemas"]["OpenModel"]>();
  let note = $state<{ text?: string; bad?: unknown } | null>(null);
  let busy = $state(false);
  let confirm = $state(false);
  function edit(m: CellModel) {
    form = { name: m.name, file: m.file, memory: quantity(m.memory), replicas: m.replicas };
    note = null;
    confirm = false;
  }
  function add() {
    adding = true;
    picked = undefined;
    note = null;
  }
  async function change(run: () => Promise<string>) {
    if (busy) return;
    busy = true;
    note = null;
    try {
      note = { text: await run() };
      form = null;
      adding = false;
      load();
    } catch (e) {
      note = { bad: e };
    } finally {
      busy = false;
    }
  }
  const save = () =>
    change(async () => {
      const f = form!;
      applied(await api.PUT("/v0/models/cell/{name}", { params: { path: { name: f.name.trim() } }, body: { file: f.file.trim(), memory: f.memory.trim(), replicas: f.replicas ?? undefined } }));
      return "Changed. It holds within a minute.";
    });
  const start = () =>
    change(async () => {
      const m = picked!;
      await runModel(m);
      return `${m.title} downloads once, then it answers.`;
    });
  const main = (m: CellModel) =>
    change(async () => {
      await thinkWith(m.model);
      return `${pretty(m.name)} answers first now, for every agent and app that names no other model.`;
    });
  const remove = () =>
    change(async () => {
      const f = form!;
      must(await api.DELETE("/v0/models/cell/{name}", { params: { path: { name: f.name } } }));
      return `${pretty(f.name)} is gone.`;
    });
  const running = $derived(form && list?.find((x) => x.name === form?.name));
  const users = $derived(running ? usedBy(running) : []);

  // Before a start: how many copies of the memory asked for fit where, a
  // changed model's own copies counted as free (E-281).
  let fits = $state<Room | null>(null);
  const fitsGuard = newest();
  $effect(() => {
    const f = form, memory = f?.memory.trim();
    if (!f || !memory) {
      fits = null;
      return;
    }
    const model = `cell-${f.name}`;
    const t = setTimeout(async () => {
      try {
        const answer = await fitsGuard(api.GET("/v0/models/room", { params: { query: { memory, model } } }));
        if (answer !== STALE) fits = must(answer);
      } catch {
        // A size the API does not read yet shows no room; saving says why.
        fits = null;
      }
    }, 250);
    return () => clearTimeout(t);
  });
</script>

{#snippet machines(r: Room, asked?: number)}
  <div class="rm">
    {#each r.machines as m (m.name)}
      <div class:off={!m.open}>
        <Icon name="server" size={16} /><b>{m.name}</b>
        <Bar pct={(1 - m.free / m.memory) * 100} label="{bytes(m.free)} free of {bytes(m.memory)}" />
        <small class:warn={m.open && m.copies === 0}>{!m.open ? "takes no new copies" : m.copies === undefined ? `${bytes(m.free)} free` : m.copies ? `fits ${m.copies === 1 ? "one copy" : `${m.copies} copies`}` : "no room"}</small>
      </div>
    {:else}
      <small>Not read yet.</small>
    {/each}
  </div>
  {#if asked !== undefined && r.copies !== undefined && r.machines.length}
    <small class:bad={r.copies < asked}>{r.copies === 0 ? "No machine has room now. It waits." : r.copies < asked ? `${r.copies} of ${asked} fit now. The rest wait.` : `${asked === 1 ? "It fits" : `All ${asked} fit`} now.`}</small>
  {/if}
{/snippet}

<Sheet title="Models in your cell" icon="home" wide {onclose}>
  <div {@attach keepEscape}>
    {#if form}
      {@const f = form}
      <form class="frm" onsubmit={(e) => (e.preventDefault(), save())}>
        <h3 class="sh-h">{pretty(f.name)}</h3>
        {#if note?.bad}<Failure error={note.bad} doing="changing the cell's own model" />{/if}
        <div class="two">
          <label>Memory per copy<input bind:value={f.memory} required autocomplete="off" placeholder="8 GB" /></label>
          <label>Copies<input type="number" min="0" step="1" bind:value={f.replicas} placeholder="1" /><small>0 stops it</small></label>
        </div>
        <details><summary>Its file</summary><label>Link<input type="url" bind:value={f.file} required autocomplete="off" /><small>With a new link the model stays silent until its file is here.</small></label></details>
        {#if fits && (f.replicas ?? 1) > 0}<div class="fl"><span>Where a copy fits now</span>{@render machines(fits, f.replicas ?? 1)}</div>{/if}
        <div class="acts">
          <button class="b p" disabled={busy}>{busy ? "Saving …" : "Save"}</button>
          <button type="button" class="b" onclick={() => (form = null)}>Cancel</button>
          {#if !confirm && !running?.main}<button type="button" class="b" onclick={() => (confirm = true)}>Remove the model</button>{/if}
        </div>
      </form>
      {#if confirm}
        <div class="cfm"><span>{users.length ? `${users.join(", ")} ${users.length === 1 ? "gets" : "get"} no answer then.` : "Nobody asks for it."} Its file goes too.</span><button class="b p" disabled={busy} onclick={remove}>Remove</button><button class="b" onclick={() => (confirm = false)}>Keep</button></div>
      {/if}
    {:else if adding}
      <form class="frm" onsubmit={(e) => (e.preventDefault(), start())}>
        <h3 class="sh-h">Add a model</h3>
        <OpenModels bind:picked fresh disabled={busy} />
        {#if note?.bad}<Failure error={note.bad} doing="adding a model to the cell" />{/if}
        <div class="acts">
          <button class="b p" disabled={busy || !picked}>{busy ? "Adding …" : picked ? `Add ${picked.title}` : "Add"}</button>
          <button type="button" class="b" onclick={() => ((adding = false), (note = null))}>Cancel</button>
        </div>
      </form>
    {:else}
      {#if note?.bad}<Failure error={note.bad} doing="changing the cell's own model" />{/if}
      {#if note?.text}<Notice>{note.text}</Notice>{/if}
      {#if failed}<Failure error={failed} doing="loading the models in your cell" onretry={load} />{/if}
      {#if !list && !failed}<p class="sh-p">Loading them …</p>{/if}
      {#each list ?? [] as m}
        {@const [word, tone] = how(m)}
        <article class="pcard md">
          <AppIcon title={pretty(m.name)} mark={mark(modelLogo(m.file + m.name))} size={44} />
          <span class="n"><b>{pretty(m.name)}</b><small>{m.search ? "Finds your documents" : m.main ? "Answers every agent and app that names no other" : usedBy(m).length ? `For ${usedBy(m).join(", ")}` : "Nobody asks for it yet"} · {quantity(m.memory)} {m.replicas === 1 ? "" : "each"}</small></span>
          <span class="st">{#if m.replicas > 1}<span class="cp" role="img" aria-label="{m.ready} of {m.replicas} copies answer">{#each Array.from({ length: Math.min(m.replicas, 8) }) as _, i (i)}<i class:on={i < m.ready}></i>{/each}</span>{/if}<span class="zs {tone}"><i></i>{word}</span></span>
          {#if m.search}<a class="b" href="/knowledge">Knowledge ›</a>{:else}<button class="b" onclick={() => edit(m)}>Change</button>{/if}
          {#if m.problem}<p class="why">{m.problem}</p>{/if}
          {#if !m.search && !m.main && m.ready}<p><button class="lk" disabled={busy} onclick={() => main(m)}>Let it answer everything</button></p>{/if}
          {#if m.room || m.waiting}<p>{cap(m.room ?? "No machine has room for it right now.")}</p>{/if}
        </article>
      {/each}
      <Ghost title="Add a model" sub="Free per question, and nothing leaves" onclick={add} />
      {#if room?.machines.length}
        <h3 class="sh-h">Memory for more</h3>
        <div class="pcard pd">{@render machines(room)}</div>
      {/if}
      {#if list?.length}<Tech cells={list.flatMap((m): [string, string][] => [[m.model, m.file], ...(m.waiting ? [[`${m.model} waits`, m.waiting] as [string, string]] : []), ...(m.raw ? [[`${m.model} says`, m.raw] as [string, string]] : [])])} />{/if}
    {/if}
  </div>
</Sheet>

<style>
  .bad {
    color: var(--bad);
  }
  .md {
    display: grid;
    grid-template-columns: 44px minmax(0, 1fr) auto auto;
    gap: 4px 14px;
    align-items: center;
    padding: 14px 16px;
  }
  .md p {
    grid-column: 2 / -1;
    margin: 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .md p.why {
    color: var(--ink);
  }
  .md p .lk {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    cursor: pointer;
  }
  details {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  summary {
    cursor: pointer;
    margin-bottom: 8px;
  }
  .n {
    display: grid;
    min-width: 0;
  }
  .n b {
    font-size: var(--t-body);
    font-weight: 600;
  }
  small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  small.warn {
    color: var(--warn-ink);
  }
  .st {
    display: grid;
    justify-items: end;
    gap: 5px;
  }
  /* One point per copy: lit once it answers. */
  .cp {
    display: flex;
    gap: 4px;
  }
  .cp i {
    width: 10px;
    height: 10px;
    border-radius: 50%;
    box-shadow: inset 0 0 0 1.5px var(--hl3);
  }
  .cp i.on {
    background: var(--ink);
    box-shadow: none;
  }
  :global(:root[data-lv]) .cp i.on {
    background: var(--g2);
    box-shadow: 0 0 7px color-mix(in oklch, var(--g2) 60%, transparent);
  }
  .rm {
    display: grid;
    gap: 10px;
  }
  .pd {
    padding: 14px 16px;
  }
  .frm .rm {
    padding: 12px 14px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: var(--ink);
  }
  .rm > div {
    display: grid;
    grid-template-columns: 16px 88px minmax(0, 1fr) 116px;
    gap: 10px;
    align-items: center;
    font-size: var(--t-sm);
  }
  .rm > div.off {
    opacity: 0.55;
  }
  .rm b {
    font-weight: 600;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .rm small {
    text-align: right;
  }
  @media (max-width: 720px) {
    .md {
      grid-template-columns: 44px minmax(0, 1fr) auto;
    }
    .md .st {
      grid-column: 2;
      grid-row: 2;
      display: flex;
      align-items: center;
      justify-content: flex-start;
      gap: 10px;
    }
    .rm > div {
      grid-template-columns: 16px 72px minmax(0, 1fr) auto;
    }
  }
</style>
