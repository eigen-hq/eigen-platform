<script lang="ts">
  // One thing an assistant or an agent prepared that needs the person's own
  // hand (E-710): they enter a password or a key here, or read what came
  // back. It goes between them and the cell; no AI sees it. The page says
  // where it goes, so nobody types a password for an address they do not know.
  import { api, ApiError, must } from "../../lib/api/client";
  import { download } from "../../lib/csv";
  import { factsOf, FILES, hidden, jobOf, labelOf, long, type Fact, type Handoff } from "../../lib/finish";
  import { ago, exact } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import { moment } from "../../shell/moment.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import Waiting from "../../ds/page/Waiting.svelte";
  import Copy from "../guide/Copy.svelte";
  import Fence from "../../ds/page/Fence.svelte";

  let { id }: { /** The link's id. */ id: string } = $props();

  let h = $state<Handoff | null>(null);
  let lost = $state<unknown>(null);
  const ended = $derived(lost instanceof ApiError && lost.problem.code === "link-ended");
  async function load() {
    lost = null;
    try {
      h = must(await api.GET("/v0/me/handoffs/{id}", { params: { path: { id } } }));
    } catch (e) {
      lost = e;
    }
  }
  $effect(() => {
    void id;
    load();
  });

  const job = $derived(h ? jobOf(h) : { title: "", button: "" });
  const facts = $derived(factsOf(h?.about));
  const agent = $derived(!!h?.task);
  const who = $derived(agent ? "The agent" : "Your assistant");
  let enter = $state<Record<string, string>>({});
  const ready = $derived(!h?.enter.length || h.enter.some((k) => enter[k]?.trim()));

  let busy = $state(false);
  let failed = $state<unknown>(null);
  // What came back: facts to read, or a file the browser keeps.
  let got = $state<{ facts: Fact[]; file: string } | null>(null);
  let shown = $state<Record<string, boolean>>({});

  async function finish() {
    if (!h || busy || !ready) return;
    busy = true;
    failed = null;
    try {
      const r = await api.POST("/v0/me/handoffs/{id}", { params: { path: { id } }, body: { enter: Object.fromEntries(Object.entries(enter).filter(([, v]) => v.trim())) }, parseAs: "blob" });
      const blob = must(r) as unknown as Blob | undefined;
      const kind = r.response.headers.get("Content-Type") ?? "";
      if (!blob?.size) got = { facts: [], file: "" };
      else if (kind.includes("json") && FILES[h.operation]) {
        const file = FILES[h.operation]!;
        download(file, JSON.parse(await blob.text()).file, "text/plain");
        got = { facts: [], file };
      } else if (kind.includes("json")) got = { facts: h.reads ? factsOf(JSON.parse(await blob.text(), (_, v) => (typeof v === "boolean" ? null : v))) : [], file: "" };
      else {
        const file = /filename="?([^";]+)"?/.exec(r.response.headers.get("Content-Disposition") ?? "")?.[1] ?? "download";
        const a = document.createElement("a");
        a.href = URL.createObjectURL(blob);
        a.download = file;
        a.click();
        setTimeout(() => URL.revokeObjectURL(a.href), 60_000);
        got = { facts: [], file };
      }
      enter = {};
      moment.show("happy");
    } catch (e) {
      failed = e;
    } finally {
      busy = false;
    }
  }
</script>

{#if lost}
  <Head title={ended ? "This link has ended." : "I could not open this."} sub={ended ? "It works for one day, and only for the person it was made for. Nothing was changed." : ""} dot="warn" />
  <div class="dgrid top"><section class="dsec wide"><Fence>{#if ended}<div class="ds-b first"><b>Ask for a new one</b><span>Tell your assistant, or the agent that sent it, that the link ended. It makes you another.</span></div><div class="go"><a class="b" href="/">To the start</a></div>{:else}<Failure error={lost} doing="opening a link to finish something" onretry={load} />{/if}</Fence></section></div>
{:else if !h}
  <Waiting title="Looking what is left to do" icon="key" />
{:else if got || h.done}
  <Head title={got?.facts.length ? "Here it is, only for you." : "Done."} sub={got?.file ? `${got.file} is in your downloads.` : agent ? "The agent knows and goes on." : "Tell your assistant that you are done, and it goes on."} />
  <div class="dgrid top">
    <section class="dsec wide"><Fence>
      <div class="ds-b first"><b>{job.title}</b>{#if !got && h.done}<span>You finished this {ago(h.done)}.{h.reads ? " What came back was shown once and is not kept here." : ""}</span>{/if}</div>
      {#if got?.facts.length}
        <p class="note"><Icon name="eye" size={14} />Keep what you need now: it is shown this once.</p>
        <div class="got">
          {#each got.facts as f, i (i)}
            {#if hidden(f.name) && !shown[i]}
              <div class="hid"><span class="cap2">{f.label}</span><span class="dots" aria-hidden="true">••••••••••</span><button type="button" class="b" aria-label="Show {f.label}" onclick={() => (shown[i] = true)}><Icon name="eye" size={14} />Show</button></div>
            {:else}<Copy value={f.value} box label={f.label} />{/if}
          {/each}
        </div>
      {/if}
      <div class="go">{#if h.task}<a class="b p" href="/agents/{h.task}">Back to the conversation</a>{:else}<a class="b" href="/">To the start</a>{/if}</div>
    </Fence></section>
  </div>
{:else}
  <Head title={h.enter.length ? "Only you enter this." : "This part is yours."} sub="{who} prepared it {ago(h.at)}. {h.enter.length ? 'What you type goes to the cell; no AI sees it.' : 'What comes back is for you; no AI sees it.'}" />
  <div class="dgrid top">
    <section class="dsec wide" class:two={h.enter.length > 0}><Fence>
      <div class="what">
        <div class="ds-b first"><b>{job.title}</b>{#if h.needsYes}<span class="yes"><Icon name="warn" size={14} />Take a moment: {h.needsYes}.</span>{/if}</div>
        {#if facts.length}
          <dl>{#each facts as f, i (i)}<div><dt>{f.label}</dt><dd>{f.value}</dd></div>{/each}</dl>
        {/if}
      </div>
      <form class="frm" onsubmit={(e) => (e.preventDefault(), finish())}>
        {#each h.enter as k (k)}
          <label>{labelOf(k)}
            {#if long(k)}<textarea rows="5" bind:value={enter[k]} spellcheck="false" autocomplete="off" disabled={busy}></textarea>
            {:else}<input type="password" bind:value={enter[k]} autocomplete="new-password" disabled={busy} />{/if}
          </label>
        {/each}
        {#if h.enter.length > 1}<small>Fill in what you have; leave the rest empty.</small>{/if}
        {#if h.enter.length && facts.length}<small>Check where it goes before you type. If something looks wrong, close the page: nothing has happened yet.</small>{/if}
        {#if failed}<Failure error={failed} doing={job.title} />{/if}
        <div class="acts"><button class="b p" disabled={busy || !ready}>{busy ? "One moment …" : job.button}</button></div>
      </form>
      <Tech cells={[["Operation", h.operation], ["Works until", exact(h.until)]]} />
    </Fence></section>
  </div>
{/if}

<style>
  .top {
    margin-top: var(--s8);
  }
  .two {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
    gap: var(--s4) var(--s8);
    align-items: start;
  }
  .two > :global(:is(.ap-f, .ap-t)) {
    grid-column: 1 / -1;
  }
  .ds-b .yes {
    display: flex;
    align-items: center;
    gap: 6px;
    color: var(--bad);
  }
  dl {
    display: grid;
    gap: 8px;
    margin: 0;
    font-size: var(--t-sm);
  }
  dl div {
    display: grid;
    grid-template-columns: minmax(96px, 0.4fr) minmax(0, 1fr);
    gap: 12px;
  }
  dt {
    color: var(--mute);
  }
  dd {
    margin: 0;
    overflow-wrap: anywhere;
    font-weight: 500;
  }
  .note {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 0 0 var(--s3);
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .got {
    display: grid;
    gap: var(--s2);
  }
  .hid {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 8px 8px 8px 14px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-size: var(--t-sm);
  }
  .hid .dots {
    flex: 1;
    color: var(--mute);
    letter-spacing: 0.1em;
    overflow: hidden;
  }
  .go {
    margin-top: var(--s4);
  }
  .go .b {
    text-decoration: none;
  }
  @media (max-width: 720px) {
    .two {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
