<script lang="ts">
  // When nobody needs an app any more (E-569): the app and its data as they
  // would be, asleep, gone with the data kept, or all of it gone. What
  // cannot be undone is said at the yes.
  import { hardlyUsed } from "../../../lib/apps";
  import { mb } from "../../../lib/container";
  import { Word } from "../../../lib/soul";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Icon from "../../../ds/Icon.svelte";
  import Section from "../../../ds/page/Section.svelte";
  import type { AppPage } from "./page.svelte";
  import Sure from "./Sure.svelte";

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
  const only = $derived(!!app.owner || !!app.copyOf);
  const going = $derived(s.changes.some((c) => c.action === "remove" && (c.phase === "WaitingForApproval" || c.phase === "Running" || c.phase === "Pending")));
  const n = $derived(s.seen);
  const statement = $derived(
    s.paused ? "It sleeps until you need it" : app.copyOf ? "It is only a copy" : s.mine ? "Yours to keep or let go" : n === undefined ? "Somebody may still need it" : n === 0 ? "Nobody used it in 30 days" : s.use && hardlyUsed(s.use) && !s.bound?.signedIn ? `Only ${Word(n).toLowerCase()} of ${s.use.mayOpen} used it in 30 days` : `${Word(n)} ${n === 1 ? "person still uses" : "people still use"} it`,
  );
  const yes = $derived(s.mine ? "" : " It runs once someone says yes.");
  const frees = $derived(s.use?.memory ? mb(s.use.memory) : "");
</script>

{#snippet scene(me: "on" | "sleep" | "gone", data: boolean)}
  <span class="sc {me}" aria-hidden="true">
    <span class="ic"><AppIcon title={s.title} mark={s.mark} state={me === "sleep" ? "sleep" : ""} size={52} /></span>
    <span class="da" class:off={!data}><Icon name="db" size={26} /></span>
  </span>
{/snippet}

<Section icon="apps" title="When you no longer need it" wide {statement}>
  <div class="three">
    {#if s.pausable}
      <div class="o">
        {@render scene(s.paused ? "on" : "sleep", true)}
        <b>{s.paused ? "Awake again" : "Asleep"}</b>
        <small>{s.paused ? "back in a minute or two" : frees ? `frees ${frees} of memory` : "everything stays"}</small>
        <span class="ax-acts">{#if s.pauseAsked}<span class="okm">{s.paused ? "It starts in a moment" : "A pause is on its way"}</span>{:else if s.paused}<button class="b p" onclick={() => s.setPaused(false)}>Start</button>{:else}<Sure {s} key="pause" label="Pause" means="Nobody can open it until you start it again. Its data and settings stay." run={() => s.setPaused(true)} />{/if}</span>
      </div>
    {/if}
    {#if going}<div class="o">{@render scene("gone", !only)}<b>Being removed</b><small></small><span class="ax-acts"><a class="lk" href="/changes">Its removal is on its way ›</a></span></div>
    {:else}
      {#if !only}
        <div class="o">
          {@render scene("gone", true)}
          <b>Gone, its data stays</b>
          <small>for an app of the same name</small>
          <span class="ax-acts"><Sure {s} key="remove" label="Remove, keep the data" means="Nobody can open it any more. An app of the same name finds the data again.{yes}" run={() => s.remove(false)} /></span>
        </div>
      {/if}
      <div class="o">
        {@render scene("gone", false)}
        <b>All of it gone</b>
        <small>for good</small>
        <span class="ax-acts"><Sure {s} key="purge" label={only ? "Remove it and its data" : "Remove and delete the data"} means="Its data goes with it, and that cannot be undone.{yes}" run={() => s.remove(true)} /></span>
      </div>
    {/if}
  </div>
</Section>

<style>
  .three {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 250px), 1fr));
    gap: 8px;
    margin-top: var(--s4);
  }
  .o {
    display: grid;
    justify-items: start;
    align-content: start;
    gap: 2px;
    min-width: 0;
    padding: 18px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .sc {
    display: flex;
    align-items: center;
    margin: 8px 0 18px;
  }
  .ic,
  .da {
    display: grid;
    place-items: center;
    animation: popin 0.5s 0.2s var(--ease) both;
  }
  .da {
    position: relative;
    width: 52px;
    height: 52px;
    margin-left: 26px;
    border-radius: 12px;
    background: var(--surface);
    animation-delay: 0.3s;
  }
  .da::before {
    content: "";
    position: absolute;
    right: 100%;
    width: 26px;
    height: 2px;
    background: var(--hl3);
  }
  .da.off {
    background: none;
    border: 1.5px dashed var(--hl3);
  }
  .da.off::before {
    background: repeating-linear-gradient(90deg, var(--hl3) 0 4px, transparent 4px 8px);
  }
  .da.off > :global(svg),
  .gone .ic > :global(.tile) {
    opacity: 0.16;
    filter: grayscale(1);
  }
  .gone .ic > :global(.tile) {
    box-shadow: none;
  }
  .gone .ic {
    border-radius: 13px;
    outline: 1.5px dashed var(--hl3);
    outline-offset: -1px;
  }
  .gone .da::before {
    background: repeating-linear-gradient(90deg, var(--hl3) 0 4px, transparent 4px 8px);
  }
  b {
    font-size: var(--t-body);
    line-height: 1.35;
  }
  small {
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.4;
  }
  .ax-acts {
    margin-top: 14px;
  }
  .ax-acts :global(.b:not(.p)) {
    background: var(--surface);
  }
</style>
