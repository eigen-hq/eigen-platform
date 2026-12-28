<script lang="ts">
  // Data protection (E-1262): the company's record of processing, which
  // writes itself from what runs. First the one question only people can
  // answer, then where people's data goes, then what there is and how it is
  // protected, and the page to hand to an authority.
  import { api, must } from "../../lib/api/client";
  import type { components, operations } from "../../lib/api/schema";
  import { countryName } from "../../lib/boundary";
  import type { Case } from "../../lib/breach";
  import { mark } from "../../lib/logos";
  import { Word } from "../../lib/layers";
  import { saveAnswer } from "../../lib/save";
  import { plural } from "../../lib/text";
  import Failure from "../../lib/ui/Failure.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import { ask } from "../../shell/ask.svelte";
  import type { IconName } from "@cell/ui/icons";
  import Icon from "@cell/ui/Icon.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import More from "../../ds/page/More.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Unread from "../../ds/page/Unread.svelte";
  import Waiting from "../../ds/page/Waiting.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Flow, { type FlowNode } from "../../ds/viz/Flow.svelte";
  import Breach from "./Breach.svelte";
  import Breaches from "./Breaches.svelte";
  import PrivacyAnswer from "./PrivacyAnswer.svelte";
  import type { PageProps } from "../page";

  let { admin, open: at, onnavigate }: PageProps = $props();
  const aCase = $derived(at?.startsWith("cases/") ? at.slice(6) : "");
  let running = $state(0);

  type View = components["schemas"]["Processing"];
  type Activity = View["activities"][number];
  type Recipient = View["recipients"][number];
  type Said = operations["setProcessing"]["requestBody"]["content"]["application/json"];

  let v = $state<View>();
  let first = $state<Case[]>();
  let failed = $state<unknown>(null);
  async function load() {
    try {
      // The headline says both, so it waits for both; the list under it says when the cases do not load.
      const [got, cases] = await Promise.all([api.GET("/v0/processing").then(must), api.GET("/v0/breaches").then(must, () => null)]);
      first = cases?.breaches;
      running = cases?.breaches.filter((b) => b.advice.do !== "nothing").length ?? 0;
      v = got;
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  $effect(() => void load());

  let busy = $state(false);
  let notKept = $state<unknown>(null);
  /** Tells what a person said; whether it is kept. */
  async function say(body: Said): Promise<boolean> {
    busy = true;
    notKept = null;
    try {
      v = must(await api.PATCH("/v0/processing", { body }));
      return true;
    } catch (e) {
      notKept = e;
      return false;
    } finally {
      busy = false;
    }
  }

  // The questions come one at a time; one put off comes last.
  let later = $state<string[]>([]);
  const idOf = (o: View["open"][number]) => `${o.kind} ${o.key ?? ""}`;
  // Apps nobody described are one question: an agent finds out about all of them at once.
  const unknown = $derived((v?.open ?? []).filter((o) => o.kind === "app"));
  const asked = $derived(unknown.length > 1 ? (v?.open ?? []).flatMap((o) => (o.kind !== "app" ? [o] : o === unknown[0] ? [{ kind: "app" as const, key: "", text: `Whose data do ${unknown.length} of your apps hold?` }] : [])) : (v?.open ?? []));
  const nameOf = (o: View["open"][number]) => activity(o.key ?? "")?.title ?? "";
  const questions = $derived([...asked].sort((a, b) => later.indexOf(idOf(a)) - later.indexOf(idOf(b))));
  const front = $derived(questions[0]);

  const OWN: Record<string, IconName> = { accounts: "team", agents: "chat", audit: "log", mail: "mail", devices: "laptop" };
  const KIND: Record<Recipient["kind"], IconName> = { hosting: "server", model: "spark", backup: "backup", mail: "mail", channel: "bell", agent: "spark", tool: "tools", service: "globe" };
  const activity = (key: string) => v?.activities.find((a) => a.key === key);
  const recipient = (key: string) => v?.recipients.find((r) => r.key === key);
  const keysOf = (r: Recipient) => [r.name, r.host?.split(".").slice(-2, -1)[0] ?? ""].filter(Boolean);
  const place = (r: Recipient) => (r.country ? `${countryName(r.country)}${r.outside ? ", outside Europe" : ""}` : (r.host ?? ""));
  const contract = (r: Recipient) => (r.contract === "signed" ? "Contract on file" : r.contract === "missing" ? "Contract open" : "No contract needed");

  // Where data goes: everything lies on the machines, so they are no way out.
  const HERE = "here";
  const flow = $derived.by(() => {
    // Apps whose data goes the same way are one line: twenty of them would be a thicket.
    const ways = new Map<string, Activity[]>();
    for (const a of v?.activities ?? []) {
      const way = `${a.app ? "app" : a.key} ${a.to.join(" ")}`;
      ways.set(way, [...(ways.get(way) ?? []), a]);
    }
    const lines = [...ways.values()].sort((a, b) => b.length - a.length);
    const left: FlowNode[] = lines.map((l) => ({ id: l[0]!.key, title: l[0]!.title, note: l.length > 1 ? `and ${l.length - 1} more ${l.length === 2 ? "app" : "apps"}` : "" }));
    const right: FlowNode[] = (v?.recipients ?? []).filter((r) => v!.activities.some((a) => a.to.includes(r.key))).map((r) => ({ id: r.key, title: r.name, note: place(r) }));
    const bands = lines.flatMap((l) => (l[0]!.to.length ? l[0]!.to : [HERE]).map((to) => ({ from: l[0]!.key, to, w: Math.sqrt(l.length) })));
    if (bands.some((b) => b.to === HERE)) right.push({ id: HERE, title: "Stays here" });
    return { left, right, bands };
  });
  const out = $derived(flow.right.filter((n) => n.id !== HERE).length);

  let open = $state<string>("");
  const one = $derived(activity(open));
  const who = $derived(recipient(open));
  let changing = $state(false);
  const close = () => ((open = ""), (changing = false), (notKept = null));
  const saidBy = (a: Activity) =>
    a.says === "person" ? `${a.by} said so` : a.says === "agent" ? `An agent wrote this for ${a.by}` : a.says === "rule" ? "What such an app usually holds. Say so if it is different." : a.says === "nobody" ? "Nobody has said it yet" : "The platform knows this by itself";

  let making = $state(false);
  let made = $state("");
  let makeFailed = $state<unknown>(null);
  async function make() {
    making = true;
    makeFailed = null;
    try {
      const r = await api.POST("/v0/processing", { parseAs: "blob" });
      made = saveAnswer(r.response, must(r) as unknown as Blob, "record-of-processing.html");
    } catch (e) {
      makeFailed = e;
    } finally {
      making = false;
    }
  }

  const owed = $derived((v?.recipients ?? []).filter((r) => r.contract === "missing").length);
  const toFix = $derived((v?.measures ?? []).reduce((n, m) => n + (m.fix ?? 0), 0));
</script>

{#snippet record()}
  {#if v}
    <Section icon="files" title="What there is" statement="{v.activities.filter((a) => a.app).length} apps, and what I keep myself" wide>
      <ul class="all">
        {#each v.activities as a (a.key)}
          <li><button type="button" class:todo={a.says === "nobody"} onclick={() => (open = a.key)}>{@render lead({ id: a.key, title: a.title })}<span>{a.title}{#if a.says === "nobody"}<small>not said yet</small>{/if}</span></button></li>
        {/each}
      </ul>
    </Section>
  {/if}
{/snippet}
{#snippet contracts()}
  {#if v}
    <Section icon="team" title="Who works with it for you" statement="Each needs a contract about it">
      {#each v.recipients.filter((r) => r.contract !== "notNeeded" || r.kind === "hosting") as r (r.key)}
        <button type="button" class="prow sr" onclick={() => (open = r.key)}>
          {#if mark(keysOf(r))}<AppIcon title={r.name} mark={mark(keysOf(r))} size={32} />{:else}<span class="mt neu"><Icon name={KIND[r.kind]} /></span>{/if}
          <span class="nm">{r.name}{#if place(r)}<small>{place(r)}</small>{/if}</span>
          <span class="tr" class:todo={r.contract === "missing"}>{contract(r)}</span>
        </button>
      {/each}
    </Section>
  {/if}
{/snippet}
{#snippet measures()}
  {#if v}
    <Section icon="shield" title="How it is protected" statement={v.measures.some((m) => m.fix) ? "Protected, with something to fix" : "Protected"}>
      {#each v.measures as m}
        <Row icon={m.fix ? "warn" : "check"} title={m.title} note={m.says}>
          {#snippet trail()}{#if m.fix && m.page}<a class="b" href={m.page}>{m.fix} to fix</a>{/if}{/snippet}
        </Row>
      {/each}
    </Section>
  {/if}
{/snippet}
{#snippet hand()}
  {#if admin}
    <Section icon="out" title="Somebody asks for it" statement="One page to hand over" caption="A data protection authority may ask for this record at any time. What is still open is marked in it." wide>
      <div class="go"><button type="button" class="b" class:p={!questions.length} disabled={making} onclick={make}><Icon name="out" size={14} />{making ? "Making the page" : "Download the record"}</button><a class="lk" href="/guide/data-protection">What stays how long ›</a></div>
    </Section>
  {/if}
{/snippet}

{#snippet lead(n: FlowNode)}
  {@const a = activity(n.id)}{@const r = recipient(n.id)}
  {#if a?.app}<AppIcon title={a.title} mark={mark([a.app, a.title])} size={24} />
  {:else if a}<Icon name={OWN[a.key] ?? "log"} size={18} />
  {:else if r}{#if mark(keysOf(r))}<AppIcon title={r.name} mark={mark(keysOf(r))} size={24} />{:else}<Icon name={KIND[r.kind]} size={18} />{/if}
  {:else}<Icon name="home" size={18} />{/if}
{/snippet}

{#if aCase}
  {#key aCase}<Breach id={aCase} {admin} />{/key}
{:else if !v && failed}
  <Unread what="what is kept about people" error={failed} doing="putting the record together" onretry={load} />
{:else if !v}
  <Waiting title="Putting your record together" />
{:else}
  <Head
    title={running ? (running === 1 ? "Data may have got out. One case needs you." : `Data may have got out. ${Word(running)} cases need you.`) : questions.length ? (questions.length === 1 ? "Your record is written, one answer is missing." : `Your record is written, ${Word(questions.length).toLowerCase()} answers are missing.`) : "Your record is complete."}
    sub="What your company does with people's data. I keep it up to date."
    dot={running ? "bad" : questions.length ? "warn" : ""}
    about="Data protection"
  />

  <div class="dgrid top">
    <Breaches {first} {admin} {onnavigate} onopen={(n) => (running = n)}>
    {#snippet children(cases)}
    <AskBand
      title="A question on data protection?"
      placeholder="Someone wants their data deleted"
      about="Data protection"
      deeds={[
        { icon: "warn", label: "Data got out", go: cases.tell },
        admin && { icon: "out", label: making ? "Making the page" : "Download the record", go: () => void make() },
      ]}
      suggest={["Do we need a data protection officer?", "Which data leaves Europe?"]}
    />
    {#if made}<div class="said"><Notice>{made} is in your downloads. Open it and print it, or send it on.</Notice></div>{/if}
    {#if makeFailed}<div class="said"><Failure error={makeFailed} doing="creating the page" onretry={make} /></div>{/if}
    {#if front}
      <Section icon="chat" title="Only you know this" statement={front.text} wide>
        {#snippet link()}{#if questions.length > 1}<span class="left">{questions.length - 1} more after this</span>{/if}{/snippet}
        {#if admin && front.kind === "app" && !front.key}
          <p class="hint">{unknown.slice(0, 5).map(nameOf).join(", ")}{unknown.length > 5 ? ` and ${unknown.length - 5} more` : ""}. I look at what each is for and write it down. You read it and change what is wrong.</p>
          <div class="go">
            {#if ask.can}<button type="button" class="b p" onclick={() => ask.open(`Please find out what these apps are for and whose data they hold, and put it into our record of processing: ${unknown.map(nameOf).join(", ")}.`, "Data protection", true)}>Find it out for me</button>{/if}
            <button type="button" class="b" onclick={() => ((open = unknown[0]!.key ?? ""), (changing = true))}>I say it myself</button>
            {#if questions.length > 1}<button type="button" class="lk" onclick={() => (later = [...later.filter((x) => x !== idOf(front)), idOf(front)])}>Ask me later</button>{/if}
          </div>
        {:else if admin}
          {#key idOf(front)}
            <PrivacyAnswer
              question={front}
              activity={activity(front.key ?? "")}
              recipient={recipient(front.key ?? "")}
              {busy}
              onsay={say}
              onlater={questions.length > 1 ? () => (later = [...later.filter((x) => x !== idOf(front)), idOf(front)]) : undefined}
            />
          {/key}
          {#if notKept && !open}<Failure error={notKept} doing="keeping your answer" />{/if}
        {:else}<p class="hint">An admin answers it here.</p>{/if}
      </Section>
    {/if}

    <Section icon="globe" title="Where people's data goes" statement={out === 0 ? "None of it leaves" : out === 1 ? "One company outside gets some of it" : `${Word(out)} companies outside get some of it`} caption="All of it lies on your machines." wide>
      <Flow left={flow.left} right={flow.right} bands={flow.bands} {lead} label="Where people's data goes" onopen={(id) => id !== HERE && (open = id)} />
    </Section>

    <More
      title="More"
      wide
      lines={[
        { key: "record", icon: "files", name: "What there is", is: plural(v!.activities.filter((a) => a.app).length, "app"), body: record, wide: true },
        { key: "contracts", icon: "team", name: "Who works with it for you", is: owed ? `${plural(owed, "contract")} missing` : "all under contract", tone: owed ? "warn" : undefined, body: contracts },
        { key: "measures", icon: "shield", name: "How it is protected", is: toFix ? `${toFix} to fix` : "protected", tone: toFix ? "warn" : undefined, body: measures },
        { key: "cases", icon: "warn", name: "When something goes wrong", is: cases.is, body: cases.body },
        { key: "tell", icon: "chat", name: "Something happened", is: "72 hours to report it", go: cases.tell },
        admin && { key: "hand", icon: "out", name: "Somebody asks for it", is: "one page to hand over", body: hand },
      ]}
    />
    {/snippet}
    </Breaches>

  </div>
{/if}

{#if one}
  {#key one.key}
    <Sheet title={one.title} icon={OWN[one.key] ?? "apps"} about="Data protection: {one.title}" onclose={close}>
      {#if changing}
        <PrivacyAnswer question={{ kind: "app", key: one.key, text: "" }} activity={one} {busy} onsay={async (b) => { const kept = await say(b); if (kept) changing = false; return kept; }} />
      {:else}
        <dl>
          <dt>What for</dt><dd>{one.purpose || "Not said yet"}</dd>
          <dt>Whose data</dt><dd>{one.people || "Not said yet"}</dd>
          <dt>Which data</dt><dd>{one.data || "Not said yet"}</dd>
          <dt>How long</dt><dd>{one.keeps}</dd>
          <dt>Who outside gets it</dt><dd>{one.to.map((k) => recipient(k)?.name).filter(Boolean).join(", ") || "Nobody"}</dd>
        </dl>
        <p class="by">{saidBy(one)}</p>
        {#if admin && one.app}<div class="go"><button type="button" class="b" onclick={() => (changing = true)}>Change it</button></div>{/if}
      {/if}
      {#if notKept}<Failure error={notKept} doing="keeping your answer" />{/if}
    </Sheet>
  {/key}
{:else if who}
  {#key who.key}
    <Sheet title={who.name} icon={KIND[who.kind]} about="Data protection: {who.name}" onclose={close}>
      <dl>
        {#if place(who)}<dt>Where</dt><dd>{place(who)}</dd>{/if}
        <dt>What they get</dt><dd>{who.data}</dd>
        <dt>Contract</dt><dd>{who.signed ? `Signed on ${new Date(`${who.signed}T00:00:00`).toLocaleDateString(undefined, { dateStyle: "long" })}` : contract(who)}</dd>
      </dl>
      {#if admin && (who.contract !== "notNeeded" || who.kind === "hosting")}
        {#if changing || who.contract === "missing"}
          <PrivacyAnswer question={{ kind: "contract", key: who.key, text: "" }} recipient={who} {busy} onsay={async (b) => { const kept = await say(b); if (kept) changing = false; return kept; }} />
        {:else}<div class="go"><button type="button" class="b" onclick={() => (changing = true)}>Change it</button></div>{/if}
      {/if}
      {#if notKept}<Failure error={notKept} doing="keeping your answer" />{/if}
    </Sheet>
  {/key}
{/if}

<style>
  .said {
    grid-column: 1 / -1;
  }
  .left,
  .hint,
  .by {
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .hint,
  .by {
    margin: var(--s3) 0 0;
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
  .go .lk {
    font-size: var(--t-sm);
  }
  button.prow {
    width: 100%;
    font: inherit;
    color: inherit;
    text-align: left;
    background: none;
    border: 0;
    cursor: pointer;
  }
  .todo {
    color: var(--warn-ink);
  }
  .all {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin: var(--s4) 0 0;
    padding: 0;
    list-style: none;
  }
  .all button {
    display: flex;
    align-items: center;
    gap: 8px;
    min-height: 40px;
    padding: 6px 14px 6px 8px;
    font: inherit;
    font-size: var(--t-sm);
    text-align: left;
    color: inherit;
    background: var(--bg-page);
    border: 0;
    border-radius: var(--r-md);
    cursor: pointer;
    transition: background var(--d1) var(--ease);
  }
  .all button:hover {
    background: var(--tint-ink);
  }
  .all button:focus-visible {
    outline: 2px solid var(--focus);
    outline-offset: 1px;
  }
  .all small {
    display: block;
    color: var(--warn-ink);
    font-size: var(--t-cap);
  }
  .all .todo {
    color: inherit;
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
  dt:first-child {
    margin-top: 0;
  }
  dd {
    margin: 0;
    overflow-wrap: anywhere;
  }
</style>
