<script lang="ts">
  // What waits for the person about this app, right under the head: a way
  // to the internet it asked for, a change to decide on, something wrong.
  import { goes, headline, safety } from "../../../lib/change";
  import { culprit } from "../../../lib/weeklog";
  import { ask } from "../../../shell/ask.svelte";
  import { ago, localTimes } from "../../../lib/time";
  import Failure from "../../../lib/ui/Failure.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Need from "../../../ds/page/Need.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import Tech from "../../../ds/page/Tech.svelte";
  import { plain } from "../../../lib/prose";
  import { plain as happened } from "./Events.svelte";
  import { first, type AppPage } from "./page.svelte";

  let { s, asks }: { s: AppPage; asks: string } = $props();
  const wrongTitle = (c: { reason?: string }) => (c.reason && c.reason !== "OwnApp" ? happened(c.reason) : "What is wrong");
  const wrong = $derived(s.admin && !s.working && !s.app?.trouble ? s.wrong : [])
  // What is wrong stands in the head; here is the one way on.
  const trouble = $derived(s.admin && !s.working && !s.app?.cutOff ? s.app?.trouble : undefined);
  // It is down (E-906): what a person can do by hand, the likeliest first.
  const down = $derived(!!trouble?.since);
  const because = $derived(culprit(s.changes, s.name, trouble?.since));
  const again = $derived(s.changes.find((c) => c.action === "restart" && Date.parse(c.createdAt) > Date.parse(trouble?.since ?? "")));
  const open = $derived(s.changes.some((c) => c.phase === "Running"));
  // One main button on the first screen: opening the app, where one can.
  const opens = $derived(!!s.app?.url && !s.app.cutOff && !s.paused);
  const keeps = $derived(!!s.app?.lastBackup && !s.app.owner && !s.app.copyOf);
</script>

{#if s.waiting.length || wrong.length || trouble || s.wishing}
  <Need>
    {#if s.wishing && s.wish}
      {@const w = s.wish}
      <Row icon="globe" title="{s.title} wants to reach {w.hosts[0]}{w.hosts.length > 1 ? ` and ${w.hosts.length - 1} more` : ''} on the internet" note="The internet is closed for it. Allow it when you know why it needs it; you close it again under Internet, further down.">
        {#snippet trail()}
          <button class="b" class:p={!opens} disabled={s.asking} onclick={() => s.setOnline(true)}>Allow the internet</button>
          <button class="b" onclick={() => (s.later = w.hosts[0] ?? "")}>Not now</button>
        {/snippet}
      </Row>
      <Tech cells={[["Its log says", w.line], ["It looked for", w.hosts.join(", ")]]} />
    {/if}
    {#each s.waiting as c (c.name)}
      {@const said = s.said[c.name]}
      <Row icon="todo" title={s.short(c)} note={goes(c) || first(plain(c.reason || safety(c)))} href={said?.word ? `/changes/${encodeURIComponent(c.name)}` : undefined}>
        {#snippet trail()}
          {#if said?.word}<span class="okm"><Icon name="check" size={14} />{said.word}</span>
          {:else}
            <button class="b" class:p={!opens} disabled={s.deciding === c.name} onclick={() => s.decide(c, true)}>Approve</button>
            <button class="b" disabled={s.deciding === c.name} onclick={() => s.decide(c, false)}>Decline</button>
            <a class="lk" href="/changes/{encodeURIComponent(c.name)}">Details</a>
          {/if}
        {/snippet}
      </Row>
      {#if said?.error}<Failure error={said.error} doing="deciding on a change of {s.title}" onretry={() => delete s.said[c.name]} />{/if}
    {/each}
    {#if trouble}
      {#if because}
        <Row icon="undo" title="It ran until the last change" note="{headline(because, s.title)}, {ago(because.finishedAt!)}. Undo that first: it often helps, and no data is lost.">
          {#snippet trail()}<button class="b p" disabled={open} onclick={() => s.undo(because)}>Undo it</button><a class="lk" href="/changes/{encodeURIComponent(because.name)}">Details</a>{/snippet}
        </Row>
      {:else if down && !again}
        <Row icon="up" title="Start it again" note="It often helps, takes a minute or two, and no data is lost.">
          {#snippet trail()}<button class="b" class:p={!ask.brain} disabled={open || s.asking} onclick={s.restart}>Restart</button>{/snippet}
        </Row>
      {/if}
      {#if down && keeps && !ask.brain}
        <Row icon="backup" title={again || because ? "Go back to a backup" : "If that does not help, go back to a backup"} note="You pick a moment when it still worked. What it holds now stays in a safety backup.">
          {#snippet trail()}<a class="b" class:p={!!again && !because} href="/backups/{encodeURIComponent(s.name)}">Pick a moment</a>{/snippet}
        </Row>
      {/if}
      <Row icon="chat" title={ask.brain ? "I find out why and repair it" : "With an AI, I find out why and repair it"} note={ask.brain ? "I look at its logs and what changed before. What cannot be undone, I ask you first." : down ? "It takes a few minutes to connect one, and helps the next time too." : "It takes a few minutes to connect one. Until then I only keep trying."}>
        {#snippet trail()}
          {#if ask.brain}
            <button class="b" class:p={!because} onclick={s.diagnose}>Repair it</button>
            {#if ask.can}<button class="b" onclick={() => ask.open(asks, `the app ${s.name}`, true)}>Ask</button>{/if}
          {:else}<button class="b" class:p={!down} onclick={() => ask.connect(s.diagnose)}>Connect an AI</button>{/if}
          {#if trouble.change}<a class="lk" href="/changes/{encodeURIComponent(trouble.change)}">The change</a>{/if}
        {/snippet}
      </Row>
      {#if trouble.raw}<Tech cells={[["What the platform saw", trouble.raw]]} />{/if}
    {/if}
    {#each wrong as c (c.type)}
      <Row icon="warn" title={wrongTitle(c)} note={first(localTimes(c.message ?? ""))}>
        {#snippet trail()}
          <button class="b" onclick={() => ask.thinking(s.diagnose)}>Let Ops diagnose it</button>
          {#if ask.can}<button class="b" onclick={() => ask.open(asks, `the app ${s.name}`, true)}>Ask</button>{/if}
        {/snippet}
      </Row>
    {/each}
  </Need>
{/if}
