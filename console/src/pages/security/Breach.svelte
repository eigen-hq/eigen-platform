<script lang="ts">
  // One case in which people's data may have got out (E-1263): how long is
  // left, the one thing to do now, one question at a time, and what is known.
  // Whoever opens it is worried, so it leads by the hand.
  import { api, must } from "../../lib/api/client";
  import type { components, operations } from "../../lib/api/schema";
  import { ended, hoursLeft, leftFor, type Case } from "../../lib/breach";
  import { saveAnswer } from "../../lib/save";
  import Failure from "../../lib/ui/Failure.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import { ask } from "../../shell/ask.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Unread from "../../ds/page/Unread.svelte";
  import Waiting from "../../ds/page/Waiting.svelte";
  import Hours from "../../ds/viz/Hours.svelte";

  type Said = operations["updateBreach"]["requestBody"]["content"]["application/json"];
  type Key = Case["open"][number]["key"];
  let { id, admin }: { id: string; admin: boolean } = $props();

  let b = $state<Case>();
  let places = $state<components["schemas"]["Breaches"]["authorities"]>([]);
  let gone = $state(false);
  let failed = $state<unknown>(null);
  let now = $state(Date.now());
  async function load() {
    try {
      const l = must(await api.GET("/v0/breaches"));
      b = l.breaches.find((x) => x.id === id);
      places = l.authorities;
      gone = !b;
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  $effect(() => {
    void id;
    void load();
    const t = setInterval(() => (now = Date.now()), 60_000);
    return () => clearInterval(t);
  });

  let busy = $state(false);
  let notKept = $state<unknown>(null);
  async function say(body: Said) {
    busy = true;
    notKept = null;
    try {
      b = must(await api.PATCH("/v0/breaches/{id}", { params: { path: { id } }, body }));
      editing = "";
      text = "";
      closing = false;
    } catch (e) {
      notKept = e;
    } finally {
      busy = false;
    }
  }

  let later = $state<string[]>([]);
  let editing = $state<Key | "">("");
  let text = $state("");
  let closing = $state(false);
  const next = $derived([...(b?.open ?? [])].sort((x, y) => later.indexOf(x.key) - later.indexOf(y.key))[0]);
  const LABEL: Record<Key, string> = { gotOut: "Did somebody get at it, or is it lost?", sensitive: "Health, bank details, passwords or papers", people: "Whose data", data: "Which data", count: "How many people", began: "When it happened", done: "What you did about it" };
  const KEYS = Object.keys(LABEL) as Key[];
  const HINT: Partial<Record<Key, string>> = { people: "Customers", data: "Names, addresses and what they ordered", count: "120", began: "On Tuesday around noon", done: "We asked the recipient to delete the mail, and they confirmed it." };
  const YES = { yes: "Yes", no: "No", unknown: "I do not know yet" } as const;
  const said = (k: Key): string => {
    const v = b?.[k];
    if (k === "gotOut" || k === "sensitive") return v ? (v === "unknown" ? "Not known yet" : YES[v as "yes"]) : "";
    return v === undefined ? "" : k === "count" ? `About ${v}` : String(v);
  };
  const keep = (k: Key) => say(k === "count" ? { count: Number(text) } : { [k]: text });
  const start = (k: Key) => ((text = k === "count" ? String(b?.count ?? "") : String(b?.[k] ?? "")), (editing = k));

  let made = $state("");
  let makeFailed = $state<unknown>(null);
  async function report() {
    makeFailed = null;
    try {
      const r = await api.POST("/v0/breaches/{id}/report", { params: { path: { id } }, parseAs: "blob" });
      made = saveAnswer(r.response, must(r) as unknown as Blob, "data-breach-report.html");
    } catch (e) {
      makeFailed = e;
    }
  }
  const about = "Data may have got out";
  const day = (at: string) => new Date(at).toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" });
</script>

{#snippet answer(k: Key)}
  {#if k === "gotOut" || k === "sensitive"}
    <div class="go">
      {#each Object.entries(YES) as [v, label] (v)}<button type="button" class="b" disabled={busy} onclick={() => say({ [k]: v as "yes" })}>{label}</button>{/each}
    </div>
  {:else}
    <form onsubmit={(e) => (e.preventDefault(), void keep(k))}>
      {#if k === "done"}<textarea bind:value={text} rows="3" maxlength="2000" placeholder={HINT[k]} aria-label={LABEL[k]}></textarea>
      {:else}<input bind:value={text} type={k === "count" ? "number" : "text"} min="0" maxlength="2000" autocomplete="off" placeholder={HINT[k]} aria-label={LABEL[k]} />{/if}
      <div class="go">
        <button class="b p" disabled={busy || String(text ?? "").trim() === ""}>{busy ? "One moment …" : "Keep it"}</button>
        {#if editing}<button type="button" class="lk" onclick={() => (editing = "")}>Leave it as it is</button>
        {:else if (b?.open.length ?? 0) > 1}<button type="button" class="lk" onclick={() => ((later = [...later.filter((x) => x !== k), k]), (text = ""))}>Ask me later</button>{/if}
      </div>
    </form>
  {/if}
{/snippet}

{#if !b && failed}
  <Unread what="this case" error={failed} doing="reading the case" onretry={load} />
{:else if gone}
  <Head title="This case is not on file." sub="It may be gone after its years, or the link is wrong." dot="none" />
  <div class="dwrap"><a class="b" href="/privacy">See all cases</a></div>
{:else if !b}
  <Waiting title="Opening the case" />
{:else}
  <Head title={b.advice.do === "nothing" ? `${ended(b)}.` : `${b.advice.title}.`} sub={b.what} dot={b.advice.do === "nothing" ? "" : hoursLeft(b, now) <= 24 && b.state === "open" ? "bad" : "warn"} {about} />
  <div class="dgrid">
    <Section icon="clock" title="What to do now" statement={b.state === "open" ? leftFor(b, now) : b.advice.title} caption={b.advice.why} wide need={b.advice.do !== "nothing"}>
      {#if b.state === "open"}<Hours left={hoursLeft(b, now)} label={leftFor(b, now)} />
        <p class="hint">Known since {day(b.knownAt)}. The law gives 72 hours from then to tell the authority, if you have to.</p>{/if}
      {#if made}<Notice>{made} is in your downloads. Copy the answers from it into the form of your authority, or send it to them.</Notice>{/if}
      {#if makeFailed}<Failure error={makeFailed} doing="creating the report" onretry={report} />{/if}
      {#if admin}
        <div class="go">
          {#if b.advice.do === "find"}
            {#if ask.can}<button type="button" class="b p" onclick={() => ask.open(`Please find out whether somebody got at people's data, whose and how many, and write what you find into the case: ${b!.what}`, about, true)}>Find it out for me</button>{/if}
            <button type="button" class="b" onclick={report}><Icon name="out" size={14} />Download the report</button>
          {:else if b.advice.do === "report"}
            <button type="button" class="b" class:p={!made} onclick={report}><Icon name="out" size={14} />Download the report</button>
            <button type="button" class="b" class:p={!!made} disabled={busy} onclick={() => say({ state: "reported" })}>I have sent it</button>
          {:else if b.advice.do === "inform"}
            {#if ask.can}<button type="button" class="b p" onclick={() => ask.open(`Please write a short letter to the people this is about, in plain words: what happened, what it can mean for them, what we did and what they can do. The case: ${b!.what}`, about, true)}>Write the letter for me</button>{/if}
            <button type="button" class="b" disabled={busy} onclick={() => say({ informed: true })}>They know</button>
          {:else if b.advice.do === "close"}
            <button type="button" class="b p" disabled={busy} onclick={() => say({ state: "notNeeded" })}>Close the case</button>
          {:else}
            {#if b.state === "reported"}<button type="button" class="b" onclick={report}><Icon name="out" size={14} />Download the report</button>{/if}
            <button type="button" class="lk" disabled={busy} onclick={() => say({ state: "open" })}>Open it again</button>
          {/if}
          {#if b.state === "open" && b.advice.do !== "close"}<button type="button" class="lk" onclick={() => ((closing = !closing), (text = ""))}>Nobody is at risk</button>{/if}
        </div>
        {#if closing}
          <form onsubmit={(e) => (e.preventDefault(), void say({ state: "notNeeded", reason: text }))}>
            <label for="why">Why nobody is at risk. It stays on file, the authority may ask later.</label>
            <textarea id="why" bind:value={text} rows="2" maxlength="2000" placeholder="The recipient is our tax adviser and deleted the mail."></textarea>
            <div class="go"><button class="b p" disabled={busy || !text.trim()}>Close the case</button></div>
          </form>
        {/if}
        {#if b.advice.do === "report"}
          <p class="hint">You send it to the authority of the place where your company is based: {#each places as p, i (p.url)}{i ? ", " : ""}<a class="lk" href={p.url} target="_blank" rel="noreferrer">{p.title}</a>{/each}</p>
        {/if}
      {/if}
      {#if b.reason}<p class="hint">{b.decidedBy ? `${b.decidedBy} wrote:` : "I closed it by myself:"} {b.reason}</p>{/if}
      {#if notKept}<Failure error={notKept} doing="keeping your answer" />{/if}
    </Section>

    {#if admin && next && !editing && !closing && b.state === "open"}
      <Section icon="chat" title="Only you know this" statement={next.text} wide>
        {#snippet link()}{#if b!.open.length > 1}<span class="left">{b!.open.length - 1} more after this</span>{/if}{/snippet}
        {#key next.key}{@render answer(next.key)}{/key}
      </Section>
    {/if}

    {#if b.state !== "notNeeded" || KEYS.some(said)}<Section icon="files" title="What stands in the report" statement={b.open.length ? "What is missing may follow later" : "All of it is answered"}>
      <dl>
        {#each KEYS.filter((k) => b!.state !== "notNeeded" || said(k)) as key (key)}
          <dt>{LABEL[key]}</dt>
          <dd>
            {#if editing === key}{@render answer(key)}
            {:else}<span class:none={!said(key)}>{said(key) || "Not known yet"}{#if b.guessed && (key === "people" || key === "data")}<small>from your record, please check</small>{/if}</span>{#if admin && said(key)}<button type="button" class="lk" onclick={() => start(key)}>Change</button>{/if}{/if}
          </dd>
        {/each}
      </dl>
    </Section>{/if}

    <Section icon="shield" title="What I know and did" wide={b.state === "notNeeded" && !KEYS.some(said)} statement={b.facts.length ? "On my side" : "Nothing on my side"} caption={b.facts.length ? "" : "It happened where I cannot see, so your answers count."}>
      {#each b.facts as f}<Row icon="check" title={f.says} />{/each}
      {#if b.app || b.device}<div class="go"><a class="b" href={b.app ? `/apps/${encodeURIComponent(b.app)}` : `/devices/${encodeURIComponent(b.device!)}`}>{b.app ? "Open the app" : "Open the computer"}</a></div>{/if}
    </Section>
    <AskBand title="Not sure what to do?" placeholder="Ask me anything about it" {about} suggest={["Do I really have to report this?", "What do I write to the people?", "How do we keep this from happening again?"]} />
  </div>
{/if}

<style>
  .hint {
    margin: var(--s3) 0 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .left {
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .go {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s3) var(--s4);
    margin-top: var(--s4);
  }
  .go .b {
    gap: 8px;
  }
  .lk {
    font-size: var(--t-sm);
  }
  form {
    display: grid;
    gap: 6px;
    max-width: 560px;
    margin-top: var(--s4);
  }
  form .go {
    margin-top: var(--s2);
  }
  label {
    font-size: var(--t-sm);
    color: var(--t2);
  }
  input,
  textarea {
    font: inherit;
    color: var(--ink);
    background: var(--bg-page);
    border: 1px solid var(--edge);
    border-radius: var(--r-md);
    padding: 9px 12px;
    min-width: 0;
    resize: vertical;
  }
  dl {
    display: grid;
    gap: 2px;
    margin: 0;
  }
  dt {
    font-size: var(--t-cap);
    color: var(--mute);
    margin-top: var(--s3);
  }
  dd {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    gap: 0 var(--s4);
    margin: 0;
    overflow-wrap: anywhere;
  }
  dd form {
    flex: 1;
    margin-top: 6px;
  }
  dd small {
    display: block;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .none {
    color: var(--mute);
  }
</style>
