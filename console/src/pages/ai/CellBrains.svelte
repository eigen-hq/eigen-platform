<script lang="ts">
  // The models the cell runs itself (E-230), one click deeper on the AI
  // page: each with its copies and who asks for it, what memory the
  // machines have for more (E-281), and the form to add or change one.
  import { api, applied, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { bytes } from "../../lib/change";
  import { newest, STALE } from "../../lib/newest";
  import { quantity } from "../../lib/text";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Ghost from "../../ds/page/Ghost.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import "../../ds/page/sheet.css";
  import { cap, keepEscape, pretty } from "./words";

  type CellModel = components["schemas"]["CellModel"];
  type Room = components["schemas"]["ModelRoom"];
  let { apps, onclose }: { apps: components["schemas"]["App"][]; onclose: () => void } = $props();

  const msg = (e: unknown) => (e instanceof Error ? e.message : String(e));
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
  $effect(() => {
    load();
    const t = setInterval(load, 10000);
    return () => clearInterval(t);
  });
  const title = (a: string) => apps.find((x) => x.name === a)?.title || a;
  const usedBy = (m: CellModel) => [...m.apps.map(title), ...m.agents.map((a) => `${cap(a)} agent`)];
  const how = (m: CellModel): [string, "" | "warn" | "off"] => (m.replicas === 0 ? ["Stopped", "off"] : m.ready >= m.replicas ? ["Answers", ""] : m.room || m.waiting ? ["Waits for room", "warn"] : ["Starting", "warn"]);

  // Add or change one; nothing is refused for lack of hardware, a copy no
  // machine can take waits and says why.
  let form = $state<{ name: string; file: string; memory: string; replicas: number | null; storage: string; known: boolean } | null>(null);
  let note = $state<{ text: string; bad?: boolean } | null>(null);
  let busy = $state(false);
  let confirm = $state(false);
  function edit(m?: CellModel) {
    form = m ? { name: m.name, file: m.file, memory: quantity(m.memory), replicas: m.replicas, storage: quantity(m.storage), known: true } : { name: "", file: "", memory: "8 GB", replicas: 1, storage: "", known: false };
    note = null;
    confirm = false;
  }
  async function change(run: (f: NonNullable<typeof form>) => Promise<string>) {
    if (!form || busy) return;
    busy = true;
    note = null;
    try {
      note = { text: await run(form) };
      form = null;
      load();
    } catch (e) {
      note = { text: msg(e), bad: true };
    } finally {
      busy = false;
    }
  }
  const save = () =>
    change(async (f) => {
      const m = applied(await api.PUT("/v0/models/cell/{name}", { params: { path: { name: f.name.trim() } }, body: { file: f.file.trim(), memory: f.memory.trim(), replicas: f.replicas ?? undefined, storage: f.storage.trim() || undefined } }));
      return `${f.known ? "Changed" : "Added"} ${pretty(m.model)}. Apps and agents ask for it as ${m.model}; its file downloads once.`;
    });
  const remove = () =>
    change(async (f) => {
      must(await api.DELETE("/v0/models/cell/{name}", { params: { path: { name: f.name } } }));
      return `${pretty(f.name)} is gone.`;
    });
  const users = $derived.by(() => {
    const m = form?.known && list?.find((x) => x.name === form?.name);
    return m ? usedBy(m) : [];
  });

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
    const model = f.known ? `cell-${f.name}` : undefined;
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
        <span class="bar" role="img" aria-label="{bytes(m.free)} free of {bytes(m.memory)}"><i style:width="{((1 - m.free / m.memory) * 100).toFixed(0)}%"></i></span>
        <small class:warn={m.open && m.copies === 0}>{!m.open ? "takes no new copies" : m.copies === undefined ? `${bytes(m.free)} free` : m.copies ? `fits ${m.copies === 1 ? "one copy" : `${m.copies} copies`}` : "no room"}</small>
      </div>
    {:else}
      <small>The machines' memory shows once I have read it.</small>
    {/each}
  </div>
  {#if asked !== undefined && r.copies !== undefined && r.machines.length}
    <small class:bad={r.copies < asked}>{r.copies === 0 ? "No machine has room for a copy now: every copy waits until one has." : r.copies < asked ? `${r.copies} of ${asked} copies fit now; the others wait until a machine has room.` : `${asked === 1 ? "The copy fits" : `All ${asked} copies fit`} now.`}</small>
  {/if}
{/snippet}

<Sheet title="Models in your cell" icon="home" wide {onclose}>
  <div {@attach keepEscape}>
    {#if form}
      {@const f = form}
      <form class="frm" onsubmit={(e) => (e.preventDefault(), save())}>
        <h3 class="sh-h">{f.known ? pretty(f.name) : "Add a model"}</h3>
        <p class="sh-p">The cell downloads the file and serves it. A copy no machine has room for waits, and says why.</p>
        {#if note?.bad}<p class="sh-said bad" role="alert">{note.text}</p>{/if}
        {#if !f.known}<label>Name<input bind:value={f.name} required pattern="[a-z]([a-z0-9\-]{'{0,38}'}[a-z0-9])?" maxlength="40" autocomplete="off" placeholder="qwen" /><small>apps and agents ask for cell-{f.name || "<name>"}</small></label>{/if}
        <label>GGUF file<input type="url" bind:value={f.file} required autocomplete="off" placeholder="https://huggingface.co/<repo>/resolve/<commit>/<file>.gguf" /><small>pinned to a commit</small></label>
        <div class="two">
          <label>Memory per copy<input bind:value={f.memory} required autocomplete="off" placeholder="8 GB" /><small>for the file and its context</small></label>
          <label>Copies<input type="number" min="0" step="1" bind:value={f.replicas} placeholder="1" /><small>each answers one request at a time; 0 stops it</small></label>
        </div>
        {#if fits && (f.replicas ?? 1) > 0}<div class="fl"><span>Where a copy fits now</span>{@render machines(fits, f.replicas ?? 1)}</div>{/if}
        {#if !f.known}<label>Storage<input bind:value={f.storage} autocomplete="off" placeholder="8 GB" /><small>room for the file; stays as made</small></label>{/if}
        <div class="acts">
          <button class="b p" disabled={busy}>{busy ? "Saving …" : f.known ? "Save" : "Add"}</button>
          <button type="button" class="b" onclick={() => (form = null)}>Cancel</button>
          {#if f.known && !confirm}<button type="button" class="b" onclick={() => (confirm = true)}>Remove the model</button>{/if}
        </div>
      </form>
      {#if f.known && confirm}
        <div class="cfm"><span>{users.length ? `${users.join(", ")} ${users.length === 1 ? "asks" : "ask"} for it, and ${users.length === 1 ? "its" : "their"} calls fail until they name another model.` : "No app or agent asks for it."} The downloaded file goes with it.</span><button class="b p" disabled={busy} onclick={remove}>Remove</button><button class="b" onclick={() => (confirm = false)}>Keep</button></div>
      {/if}
    {:else}
      <p class="sh-p">Open models on your own machines, for the apps and agents that ask for them. What they read never leaves the cell, and they cost nothing per question.</p>
      {#if note}<p class="sh-said" role="status">{note.text}</p>{/if}
      {#if failed}<Failure error={failed} doing="reading the models in your cell" onretry={load} />{/if}
      {#if !list && !failed}<p class="sh-p">Reading them …</p>{/if}
      {#each list ?? [] as m (m.name)}
        {@const [word, tone] = how(m)}
        <article class="pcard md">
          <span class="home"><Icon name="home" size={22} /></span>
          <span class="n"><b>{pretty(m.name)}</b><small>{m.search ? "Finds things in your documents" : usedBy(m).length ? `For ${usedBy(m).join(", ")}` : "Nobody asks for it yet"} · {quantity(m.memory)} {m.replicas === 1 ? "" : "each"}</small></span>
          <span class="st">{#if m.replicas > 1}<span class="cp" role="img" aria-label="{m.ready} of {m.replicas} copies answer">{#each Array.from({ length: Math.min(m.replicas, 8) }) as _, i (i)}<i class:on={i < m.ready}></i>{/each}</span>{/if}<span class="zs {tone}"><i></i>{word}</span></span>
          {#if m.search}<a class="b" href="/knowledge">Knowledge ›</a>{:else}<button class="b" onclick={() => edit(m)}>Change</button>{/if}
          {#if m.room || m.waiting}<p>{cap(m.room ?? "No machine has room for it right now.")}</p>{/if}
        </article>
      {/each}
      <Ghost title="Add a model" sub="An open model by its file; apps ask for it by name" onclick={() => edit()} />
      {#if room?.machines.length}
        <h3 class="sh-h">Memory for more</h3>
        <div class="pcard pd">{@render machines(room)}</div>
      {/if}
      {#if list?.length}<Tech cells={list.flatMap((m): [string, string][] => [[m.model, m.file], ...(m.waiting ? [[`${m.model} waits`, m.waiting] as [string, string]] : [])])} />{/if}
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
  .home {
    width: 44px;
    height: 44px;
    display: grid;
    place-items: center;
    border-radius: 10px;
    background: var(--surface);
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
    color: var(--warn-ink, var(--warn));
  }
  .st {
    display: grid;
    justify-items: end;
    gap: 5px;
  }
  /* One dot per copy: full once it answers. */
  .cp {
    display: flex;
    gap: 4px;
  }
  .cp i {
    width: 10px;
    height: 10px;
    border-radius: 3px;
    box-shadow: inset 0 0 0 1.5px var(--hl3);
  }
  .cp i.on {
    background: var(--ink);
    box-shadow: none;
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
  .bar {
    height: 8px;
    border-radius: var(--r-pill);
    background: var(--hl);
    overflow: hidden;
  }
  .bar i {
    display: block;
    height: 100%;
    border-radius: inherit;
    background: var(--viz);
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
