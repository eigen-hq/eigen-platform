<script lang="ts">
  // The cases in which people's data may have got out (E-1263), on Data
  // protection: an open one leads, with its time; without one it is a quiet
  // line and a way to say that something happened.
  import type { Snippet } from "svelte";
  import { api, must } from "../../lib/api/client";
  import { ended, hoursLeft, leftFor, type Case } from "../../lib/breach";
  import { saveAnswer } from "../../lib/save";
  import { plural } from "../../lib/text";
  import Failure from "../../lib/ui/Failure.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Hours from "../../ds/viz/Hours.svelte";
  import TellBreach from "./TellBreach.svelte";

  let { first, admin, onnavigate, onopen, children }: { /** The cases the page has read already, so that nothing moves in above the rest. */ first?: Case[]; admin: boolean; /** What stands between the open cases and the rest. */ children?: Snippet<[{ is: string; body: Snippet; alarms: Snippet; tell: () => void }]>; onnavigate: (href: string) => void; /** How many are open. */ onopen?: (n: number) => void } = $props();
  // svelte-ignore state_referenced_locally
  let all = $state<Case[] | undefined>(first);
  let failed = $state<unknown>(null);
  let now = $state(Date.now());
  let telling = $state(location.hash === "#tell");
  async function load() {
    try {
      all = must(await api.GET("/v0/breaches")).breaches;
      onopen?.(open.length);
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  $effect(() => {
    void load();
    const t = setInterval(() => (now = Date.now()), 60_000);
    return () => clearInterval(t);
  });
  const open = $derived((all ?? []).filter((b) => b.advice.do !== "nothing"));
  const past = $derived((all ?? []).filter((b) => b.advice.do === "nothing"));
  const to = (b: Case) => `/privacy/cases/${b.id}`;

  let saved = $state("");
  let notMade = $state<unknown>(null);
  async function register() {
    notMade = null;
    try {
      const r = await api.POST("/v0/breaches/register", { parseAs: "blob" });
      saved = saveAnswer(r.response, must(r) as unknown as Blob, "data-breach-register.html");
    } catch (e) {
      notMade = e;
    }
  }
</script>

{#snippet cases()}
  <Section icon="shield" title="When something goes wrong" statement={past.length ? (past.length === 1 ? "One case on file" : `${past.length} cases on file`) : failed ? "The cases did not load" : "No case so far"} caption="A mail to the wrong address, a lost stick, a folder everyone could open: say so, and I tell you whether an authority has to know." wide>
    {#if failed}<Failure error={failed} doing="reading the cases" onretry={load} />{/if}
    {#each past.slice(0, 5) as b (b.id)}
      <Row icon="check" title={b.what} note={ended(b)}>{#snippet trail()}<a class="b" href={to(b)}>Open</a>{/snippet}</Row>
    {/each}
    {#if saved}<Notice>{saved} is in your downloads.</Notice>{/if}
    {#if notMade}<Failure error={notMade} doing="creating the page" onretry={register} />{/if}
    <div class="go">
      <button type="button" class="b" onclick={() => (telling = true)}>Something happened</button>
      {#if admin && all?.length}<button type="button" class="lk" onclick={register}>Download all cases</button>{/if}
    </div>
  </Section>
{/snippet}

{#snippet alarms()}
  {#each open as b (b.id)}
    <Section icon="warn" title="Data may have got out" statement={b.what} caption={b.by ? `${b.by} said so.` : ""} wide need>
      {#if b.state === "open"}
        <Hours left={hoursLeft(b, now)} label={leftFor(b, now)} />
        <p class="hint">{leftFor(b, now)} to tell the data protection authority, if you have to.</p>
      {/if}
      <p class="adv"><b>{b.advice.title}.</b> {b.advice.why}</p>
      <div class="go"><a class="b p" href={to(b)}>Open the case</a></div>
    </Section>
  {/each}
{/snippet}

{@render children?.({ is: past.length ? plural(past.length, "case") : failed ? "could not be read" : "no case so far", body: cases, alarms, tell: () => (telling = true) })}

{#if telling}
  <Sheet title="What happened?" icon="shield" about="Data may have got out" onclose={() => (telling = false)}>
    <p class="hint">A sentence is enough. The 72 hours the law gives start now, so say it even if you are not sure.</p>
    <TellBreach oncase={(id) => onnavigate(`/privacy/cases/${id}`)} />
  </Sheet>
{/if}

<style>
  .hint {
    margin: 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .adv {
    margin: var(--s4) 0 0;
    max-width: 68ch;
  }
  .go {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s3) var(--s4);
    margin-top: var(--s4);
  }
  .lk {
    font-size: var(--t-sm);
  }
</style>
