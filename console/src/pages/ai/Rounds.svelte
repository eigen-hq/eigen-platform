<script lang="ts">
  // The round (E-891): an agent looks after everything without anyone
  // asking and writes what it found as a letter. The last letter, when the
  // next one comes, and how often: that is all there is to decide.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { itemPath } from "../../lib/route";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import Prose from "../../lib/ui/Prose.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import { letterLine, rhythm, RHYTHMS, type Rounds } from "../../lib/rounds";

  let { rounds, onsaved, onopen }: { rounds: Rounds; onsaved: (r: Rounds) => void; onopen: (href: string) => void } = $props();

  let busy = $state<"" | "every" | "now">("");
  let failed = $state<{ error: unknown; doing: string; again: () => void } | null>(null);
  async function run(what: "every" | "now", doing: string, f: () => Promise<void>) {
    busy = what;
    failed = null;
    try {
      await f();
    } catch (error) {
      failed = { error, doing, again: () => run(what, doing, f) };
    } finally {
      busy = "";
    }
  }
  const set = (every: Rounds["every"]) => every !== rounds.every && run("every", "changing how often I look", async () => onsaved(must(await api.PUT("/v0/rounds", { body: { every } }))));
  const now = () =>
    run("now", "starting my routine check", async () => {
      const t: components["schemas"]["Task"] = must(await api.POST("/v0/tasks", { body: { kind: "round" } }));
      onopen(itemPath("/agents", t.name));
    });
  const says = $derived(rhythm(rounds));
</script>

<Section icon="sun" title="My routine check" wide statement={says.statement} caption={says.next}>
  {#snippet link()}{#if rounds.letter}<a class="lk" href={itemPath("/agents", rounds.letter.task)}>The whole letter ›</a>{/if}{/snippet}
  <div class="rd">
    <Mascot mood={rounds.running ? "think" : rounds.letter?.recommends ? "ask" : rounds.letter ? "happy" : "neutral"} size={56} ring={!!rounds.running} />
    <div class="say">
      {#if rounds.running}
        <p class="agentv">I am going through everything right now.</p>
        <a class="lk" href={itemPath("/agents", rounds.running)}>See how far I am ›</a>
      {:else if rounds.letter}
        <p><Prose inline text={rounds.letter.summary} /></p>
        <small>{letterLine(rounds.letter)} {ago(rounds.letter.at)}</small>
      {:else}
        <p>I check what no alarm tells you: what keeps coming back, what runs out, what is open and nobody uses. What can be undone I repair, and for the rest I tell you what I would do.</p>
      {/if}
    </div>
  </div>
  {#if failed}<Failure error={failed.error} doing={failed.doing} onretry={failed.again} />{/if}
  <div class="pline0 end">
    <span class="cap2">How often</span>
    <Seg bind:value={() => rounds.every, set} options={RHYTHMS} label="How often I look after everything by myself" />
    {#if !rounds.running}<button class="b p" disabled={busy === "now"} onclick={now}>{busy === "now" ? "One moment …" : "Look now"}</button>{/if}
  </div>
</Section>

<style>
  .rd {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    align-items: center;
    gap: var(--s4);
    margin: var(--s4) 0;
    padding: var(--s4);
    border-radius: var(--r-lg);
    background: var(--bg-page);
  }
  .say p {
    margin: 0;
    line-height: 1.5;
    color: var(--ink);
    text-wrap: pretty;
  }
  .say small {
    display: block;
    margin-top: 4px;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  @container sec (max-width: 520px) {
    .rd {
      align-items: start;
      padding: var(--s3);
      gap: var(--s3);
    }
  }
</style>
