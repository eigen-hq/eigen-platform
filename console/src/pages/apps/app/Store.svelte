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
  import { gib, type AppPage } from "./page.svelte";
  import Sure from "./Sure.svelte";

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
  const was = (k: string) => gib(k === "db" ? s.db.size : s.vols.find((v) => `v:${v.name}` === k)?.size);
  let room = $state<Record<string, number>>(
    untrack(() => Object.fromEntries([...s.vols.filter((v) => gib(v.size)).map((v) => [`v:${v.name}`, Math.ceil(gib(v.size))]), ...(s.db.engine === "postgres" && gib(s.db.size) ? [["db", Math.ceil(gib(s.db.size))]] : [])])),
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
  <span class="mc on"><Icon name="server" size={20} /><b>{home[0] ?? "No machine yet"}</b><small>{app.data ? `${quantity(app.data.size)} for its data` : "keeps no data"}</small></span>
  {#if app.data}
    <span class="ln" class:go={copying} class:off={!s.copyOn}></span>
    <span class="mc" class:on={s.copyOn}><Icon name="copy" size={20} /><b>{s.copyOn ? (home[1] ?? "A second machine") : "No second copy"}</b><small>{s.copyOn ? (copying ? "being copied now" : app.data.secondCopy === "Waiting" ? "waits for a machine" : "the same data, kept in step") : "the nightly backup is there"}</small></span>
  {/if}
</div>

<div class="ax-card gap">
  {#if s.admin && app.data && app.data.volumes > 0 && !app.owner}
    <Row icon="copy" title={s.copyOn ? "Second copy on" : "Second copy off"} note={s.copyAsked ? "A change of the second copy is on its way" : s.copyOn ? `Costs ${quantity(app.data.size)} more disk` : `Would cost ${quantity(app.data.size)} more disk; most apps do not need it`}>
      {#snippet trail()}{#if !s.copyAsked}<Sure {s} key="copy" label={s.copyOn ? "Drop the second copy" : "Keep a second copy"} run={() => s.setCopy(!s.copyOn)} />{/if}{/snippet}
    </Row>
  {/if}
  {#if s.nodes.length > 1}<Row icon="server" title="Where it runs" note={s.machines.join(", ") || "No machine yet"}>{#snippet trail()}<button class="lk" onclick={() => s.show("placement")}>Change ›</button>{/snippet}</Row>{/if}
  {#if s.mine}<Row icon="files" title="Data from another app" note="Copy data in from an app you may use">{#snippet trail()}<button class="lk" onclick={() => s.show("datacopy")}>Open ›</button>{/snippet}</Row>{/if}
  {#if s.mine && s.needs.database}<Row icon="db" title="Its database" note="Connect a client of your own">{#snippet trail()}<button class="lk" onclick={() => s.show("database")}>Open ›</button>{/snippet}</Row>{/if}
  <Row icon="server" title="All the storage" note="Who takes how much, and how long it lasts" href="/storage" />
</div>

{#if s.growable && s.admin}
  <h3 class="ax-h">Give it more room</h3>
  {#if s.growAsked}<p class="ax-note">More room is on its way.</p>{:else}
    <div class="ax-card">
      {#each Object.keys(room) as k (k)}
        <Row icon="db" title={k === "db" ? "Its database" : `Its files, ${k.slice(2)}`} note="Has {was(k)} GB now">
          {#snippet trail()}<Stepper value="{room[k]} GB" label="Room in GB" down={() => (room[k] = Math.max(Math.ceil(was(k)), (room[k] ?? 0) - 1))} up={() => (room[k] = Math.min(10000, (room[k] ?? 0) + 1))} min={(room[k] ?? 0) <= Math.ceil(was(k))} />{/snippet}
        </Row>
      {/each}
    </div>
    <p class="ax-note">Room only grows: no rollback makes it smaller again.{#if grows.length}{" "}Takes {grows.reduce((n, [k, v]) => n + v - was(k), 0)} GB more of the cell's disk{s.copyOn ? ", twice with the second copy" : ""}.{/if}</p>
    {#if failed}<Failure error={failed} doing="giving {s.title} more room" />{/if}
    <div class="ax-acts gap"><button class="b p" disabled={!may || !grows.length || s.asking} onclick={save}>{s.mine ? "Grow it now" : "Propose"}</button></div>
  {/if}
{/if}

<style>
  .gap {
    margin-top: var(--s3);
  }
  .lie {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(24px, 64px) minmax(0, 1fr);
    align-items: center;
  }
  .lie:has(> :only-child) {
    grid-template-columns: minmax(0, 1fr);
  }
  .mc {
    display: grid;
    justify-items: center;
    gap: 2px;
    padding: var(--s4) var(--s3);
    border-radius: var(--r-md);
    border: 1.5px dashed var(--hl3);
    text-align: center;
    color: var(--mute);
    min-width: 0;
  }
  .mc.on {
    border: 1.5px solid var(--ink);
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
  .ln {
    height: 1.5px;
    background: var(--ink);
  }
  .ln.off {
    background: none;
    border-top: 1.5px dashed var(--hl3);
  }
  .ln.go {
    background: repeating-linear-gradient(90deg, var(--ink) 0 8px, transparent 8px 16px);
    background-size: 16px 100%;
  }
  @media (prefers-reduced-motion: no-preference) {
    .ln.go {
      animation: run 0.8s linear infinite;
    }
  }
  @keyframes run {
    to {
      background-position: 16px 0;
    }
  }
</style>
