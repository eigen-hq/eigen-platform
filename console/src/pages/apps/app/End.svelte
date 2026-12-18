<script lang="ts">
  // When nobody needs an app any more (E-569): pause it, which keeps all of
  // it, or remove it, which asks twice. Wide and calm, at the end.
  import { hardlyUsed, pauseMeans } from "../../../lib/apps";
  import { Word } from "../../../lib/soul";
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
</script>

<Section icon="apps" title="When you no longer need it" wide {statement} caption={s.pausable ? "A pause frees its memory and leaves everything as it is. Removing asks twice." : app.owner ? "It is a personal app: it goes at once, and its data with it." : "Removing asks twice."}>
  <div class="two">
    {#if s.pausable}
      <div class="o">
        <span class="mt neu"><Icon name="moon" /></span>
        <span><b>{s.paused ? "Start it again" : "Pause it"}</b><small>{s.paused ? "It is back in a minute or two, as it was." : pauseMeans(s.title, s.use?.memory)}</small>
          <span class="ax-acts">{#if s.pauseAsked}<span class="okm">{s.paused ? "It starts in a moment" : "A pause is on its way"}</span>{:else if s.paused}<button class="b p" onclick={() => s.setPaused(false)}>Start</button>{:else}<Sure {s} key="pause" label="Pause" run={() => s.setPaused(true)} />{/if}</span></span>
      </div>
    {/if}
    <div class="o">
      <span class="mt neu"><Icon name="x" /></span>
      <span><b>Remove it</b><small>{only ? `${s.title} goes, and its data with it.` : `Keep the data, and an app of the same name finds it again. Or let all of it go.`}{s.mine ? "" : " It runs once someone says yes."}</small>
        <span class="ax-acts">
          {#if going}<a class="lk" href="/changes">Its removal is on its way ›</a>
          {:else}
            {#if !only && s.confirming !== "purge"}<Sure {s} key="remove" label="Remove, keep the data" run={() => s.remove(false)} />{/if}
            {#if s.confirming !== "remove"}<Sure {s} key="purge" label={only ? "Remove it and its data" : "Remove and delete the data"} run={() => s.remove(true)} />{/if}
          {/if}
        </span></span>
    </div>
  </div>
</Section>

<style>
  .two {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 300px), 1fr));
    gap: 24px 32px;
    margin-top: var(--s4);
  }
  .o {
    display: flex;
    gap: 12px;
    align-items: flex-start;
  }
  .o > span:last-child {
    display: grid;
    gap: 2px;
    min-width: 0;
  }
  .mt {
    width: 32px;
    height: 32px;
    flex: none;
  }
  .mt :global(svg) {
    width: 17px;
    height: 17px;
  }
  b {
    font-size: var(--t-sm);
    line-height: 1.35;
  }
  small {
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.4;
    max-width: 46ch;
  }
  .ax-acts {
    margin-top: 10px;
  }
</style>
