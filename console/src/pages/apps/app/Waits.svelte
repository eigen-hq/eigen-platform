<script lang="ts">
  // What waits for the person about this app, right under the head: a way
  // to the internet it asked for, a change to decide on, something wrong.
  import { safety } from "../../../lib/change";
  import { ask } from "../../../shell/ask.svelte";
  import { localTimes } from "../../../lib/time";
  import Failure from "../../../lib/ui/Failure.svelte";
  import Icon from "../../../ds/Icon.svelte";
  import Need from "../../../ds/page/Need.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import Tech from "../../../ds/page/Tech.svelte";
  import { plain } from "../../../lib/prose";
  import { first, type AppPage } from "./page.svelte";

  let { s, asks }: { s: AppPage; asks: string } = $props();
  const wrongTitle = (c: { reason?: string }) => (c.reason && c.reason !== "OwnApp" ? c.reason.replace(/([a-z])([A-Z])/g, "$1 $2") : "What is wrong");
  const wrong = $derived(s.admin && !s.working && !s.app?.trouble ? s.wrong : [])
  // What is wrong stands in the head; here is the one way on.
  const trouble = $derived(s.admin && !s.working && !s.app?.cutOff ? s.app?.trouble : undefined);
</script>

{#if s.waiting.length || wrong.length || trouble || s.wishing}
  <Need>
    {#if s.wishing && s.wish}
      {@const w = s.wish}
      <Row icon="globe" title="{s.title} wants to reach {w.hosts[0]}{w.hosts.length > 1 ? ` and ${w.hosts.length - 1} more` : ''} on the internet" note="The internet is closed for it. Allow it when you know why it needs it; you close it again under Outside in the picture.">
        {#snippet trail()}
          <button class="b p" disabled={s.asking} onclick={() => s.setOnline(true)}>Allow the internet</button>
          <button class="b" onclick={() => (s.later = w.hosts[0] ?? "")}>Not now</button>
        {/snippet}
      </Row>
      <Tech cells={[["Its log says", w.line], ["It looked for", w.hosts.join(", ")]]} />
    {/if}
    {#each s.waiting as c (c.name)}
      {@const said = s.said[c.name]}
      <Row icon="todo" title={s.short(c)} note={first(plain(c.reason || safety(c)))} href={said?.word ? `/changes/${encodeURIComponent(c.name)}` : undefined}>
        {#snippet trail()}
          {#if said?.word}<span class="okm"><Icon name="check" size={14} />{said.word}</span>
          {:else}
            <button class="b p" disabled={s.deciding === c.name} onclick={() => s.decide(c, true)}>Yes</button>
            <button class="b" disabled={s.deciding === c.name} onclick={() => s.decide(c, false)}>No</button>
            <a class="lk" href="/changes/{encodeURIComponent(c.name)}">Details</a>
          {/if}
        {/snippet}
      </Row>
      {#if said?.error}<Failure error={said.error} doing="deciding on a change of {s.title}" onretry={() => delete s.said[c.name]} />{/if}
    {/each}
    {#if trouble}
      <Row icon="chat" title={ask.brain ? "I find out why and repair it" : "With an AI, I find out why and repair it"} note={ask.brain ? "I look at its logs and what changed before. What cannot be taken back, I ask you first." : "It takes a few minutes to connect one. Until then I only keep trying."}>
        {#snippet trail()}
          {#if ask.brain}
            <button class="b p" onclick={s.diagnose}>Repair it</button>
            {#if ask.can}<button class="b" onclick={() => ask.open(asks, `the app ${s.name}`, true)}>Ask</button>{/if}
          {:else}<a class="b p" href="/ai">Connect an AI</a>{/if}
          {#if trouble.change}<a class="lk" href="/changes/{encodeURIComponent(trouble.change)}">The change</a>{/if}
        {/snippet}
      </Row>
      {#if trouble.raw}<Tech cells={[["What the platform saw", trouble.raw]]} />{/if}
    {/if}
    {#each wrong as c (c.type)}
      <Row icon="warn" title={wrongTitle(c)} note={first(localTimes(c.message ?? ""))}>
        {#snippet trail()}
          <button class="b" onclick={s.diagnose}>Let Ops diagnose it</button>
          {#if ask.can}<button class="b" onclick={() => ask.open(asks, `the app ${s.name}`, true)}>Ask</button>{/if}
        {/snippet}
      </Row>
    {/each}
  </Need>
{/if}
