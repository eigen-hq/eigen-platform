<script lang="ts">
  // Where an app's data lies: the machine it runs on and, when asked, a
  // second one that holds a copy (E-244); how much room it has, and more of
  // it (E-383). Room only grows, since a rollback keeps the new size.
  import { untrack } from "svelte";
  import { quantity } from "../../../lib/text";
  import Failure from "../../../lib/ui/Failure.svelte";
  import Icon from "../../../ds/Icon.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import Stepper from "../../../ds/page/Stepper.svelte";
  import Wires from "../../../ds/viz/Wires.svelte";
  import { gib, type AppPage } from "./page.svelte";
  import Sure from "./Sure.svelte";

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
  const was = (k: string) => gib(k === "db" ? s.db.size : s.vols.find((v) => `v:${v.name}` === k)?.size);
  let room = $state<Record<string, number>>(
    untrack(() => Object.fromEntries([...s.vols.filter((v) => gib(v.size)).map((v) => [`v:${v.name}`, Math.ceil(gib(v.size))]), ...(s.needs.database && gib(s.db.size) ? [["db", Math.ceil(gib(s.db.size))]] : [])])),
  );
  const grows = $derived(Object.entries(room).filter(([k, n]) => n > was(k)));
  const may = $derived(s.admin && s.growable && !s.growAsked);
  let failed = $state<unknown>(null);
  // Sizes in GiB; a size that is no whole GiB stays as it is.
  async function save() {
    if (s.asking || !grows.length) return;
    s.asking = true;
    failed = null;
    const grown = (k: string, old: unknown) => ((room[k] ?? 0) > was(k) ? `${room[k]}Gi` : old);
    const p: Record<string, unknown> = {};
    if (grows.some(([k]) => k.startsWith("v:"))) p.volumes = s.vols.map((v) => ({ ...v, size: grown(`v:${v.name}`, v.size) }));
    if (grows.some(([k]) => k === "db")) p.database = { size: grown("db", s.db.size) };
    const what = grows.map(([k, n]) => `${k === "db" ? "the database" : `volume ${k.slice(2)}`} to ${n} GB`).join(", ");
    try {
      await s.patch({ needs: p }, `More room: ${what}, from the console`);
      s.close();
    } catch (e) {
      failed = e;
    }
    s.asking = false;
  }
  const home = $derived(app.data?.machines?.length ? app.data.machines : s.machines);
  const copying = $derived(app.data?.secondCopy === "Copying");
</script>

<div class="lie" role="img" aria-label="Its data lies on {home.join(' and ') || 'no machine yet'}{s.copyOn ? ', with a second copy' : ''}">
  {#if app.data}<Wires wires={[{ from: "one", to: "two", state: s.copyOn && app.data.secondCopy !== "Waiting" ? "works" : "rest", both: !copying, dashed: !s.copyOn }]} />{/if}
  <span class="mc on" data-at="one"><Icon name="server" size={20} /><b>{home[0] ?? "No machine yet"}</b><small>{app.data ? `${quantity(app.data.size)} for its data` : "keeps no data"}</small></span>
  {#if app.data}
    <span class="mc" class:on={s.copyOn} data-at="two"><Icon name="copy" size={20} /><b>{s.copyOn ? (home[1] ?? "A second machine") : "No second copy"}</b><small>{s.copyOn ? (copying ? "being copied now" : app.data.secondCopy === "Waiting" ? "waits for a machine" : "the same data, kept in step") : "the nightly backup is there"}</small></span>
  {/if}
</div>
{#if s.admin && app.data && app.data.volumes > 0 && !app.owner}
  <div class="ax-acts end">{#if s.copyAsked}<small>A change of the second copy is on its way</small>{:else}<Sure {s} key="copy" label={s.copyOn ? "Drop the second copy" : "Keep a second copy"} means={s.copyOn ? `Frees ${quantity(app.data.size)} of disk.` : `Takes ${quantity(app.data.size)} more disk. Most apps do not need it.`} run={() => s.setCopy(!s.copyOn)} />{/if}</div>
{/if}

{#if s.growable && s.admin}
  <h3 class="ax-h">Give it more room</h3>
  {#if s.growAsked}<p class="ax-note">More room is on its way.</p>{:else}
    {#if !app.owner && !app.copyOf}<p class="ax-note">It gets more by itself before it runs full. Here you can give it more ahead of time.</p>{/if}
    <div class="ax-card">
      {#each Object.keys(room) as k (k)}
        <Row icon="db" title={k === "db" ? "Its database" : `Its files, ${k.slice(2)}`} note="{was(k)} GB now">
          {#snippet trail()}<Stepper value="{room[k]} GB" label="Room in GB" down={() => (room[k] = Math.max(Math.ceil(was(k)), (room[k] ?? 0) - 1))} up={() => (room[k] = Math.min(10000, (room[k] ?? 0) + 1))} min={(room[k] ?? 0) <= Math.ceil(was(k))} />{/snippet}
        </Row>
      {/each}
    </div>
    {#if failed}<Failure error={failed} doing="giving {s.title} more room" />{/if}
    <div class="ax-acts gap"><button class="b p" disabled={!may || !grows.length || s.asking} onclick={save}>{s.verb === "Save" ? "Grow it now" : "Propose"}</button>{#if grows.length}<small>Takes {grows.reduce((n, [k, v]) => n + v - was(k), 0)} GB{s.copyOn ? ", twice with the second copy" : ""}. Room never shrinks again.</small>{/if}</div>
  {/if}
{/if}
<div class="ax-pills">
  {#if s.nodes.length > 1}<button class="ax-pill" onclick={() => s.show("placement")}><Icon name="server" size={14} />Where it runs</button>{/if}
  {#if s.mine}<button class="ax-pill" onclick={() => s.show("datacopy")}><Icon name="files" size={14} />Data from another app</button>{/if}
  {#if s.mine && s.needs.database}<button class="ax-pill" onclick={() => s.show("database")}><Icon name="db" size={14} />Its database</button>{/if}
  <a class="ax-pill" href="/storage"><Icon name="server" size={14} />All the storage</a>
</div>

<style>
  .gap {
    margin-top: var(--s3);
  }
  .end {
    justify-content: flex-end;
    margin-top: 8px;
  }
  .ax-acts small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .lie {
    position: relative;
    display: flex;
    align-items: center;
    gap: clamp(36px, 14cqw, 88px);
  }
  .mc {
    flex: 1 1 0;
    display: grid;
    justify-items: center;
    gap: 2px;
    padding: var(--s4) var(--s3);
    border-radius: var(--r-md);
    box-shadow: inset 0 0 0 1px var(--hl);
    text-align: center;
    color: var(--mute);
    min-width: 0;
  }
  .mc.on {
    box-shadow: none;
    background: var(--bg-page);
    color: var(--ink);
  }
  .mc b {
    margin-top: 6px;
    font-size: var(--t-sm);
    overflow-wrap: anywhere;
  }
  .mc small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
</style>
