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
  import Front from "../../ds/page/Front.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Glance from "../../ds/page/Glance.svelte";
  import Kept from "./Kept.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Unread from "../../ds/page/Unread.svelte";
  import Waiting from "../../ds/page/Waiting.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Rooms, { type Outside } from "../../ds/viz/Rooms.svelte";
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
  /** The platform's own things by a name that fits under a tile. */
  const SHORT: Record<string, string> = { accounts: "Accounts", agents: "Agents", audit: "Activity", mail: "Mail", devices: "Devices" };
  const KIND: Record<Recipient["kind"], IconName> = { hosting: "server", model: "spark", backup: "backup", mail: "mail", channel: "bell", agent: "spark", tool: "tools", service: "globe" };
  const activity = (key: string) => v?.activities.find((a) => a.key === key);
  const recipient = (key: string) => v?.recipients.find((r) => r.key === key);
  const keysOf = (r: Recipient) => [r.name, r.host?.split(".").slice(-2, -1)[0] ?? ""].filter(Boolean);
  const place = (r: Recipient) => (r.country ? `${countryName(r.country)}${r.outside ? ", outside Europe" : ""}` : (r.host ?? ""));
  const contract = (r: Recipient) => (r.contract === "signed" ? "Contract on file" : r.contract === "missing" ? "Contract open" : "No contract needed");

  // Who outside gets some of it, those outside Europe first.
  const outside = $derived<Outside[]>(
    (v?.recipients ?? [])
      .filter((r) => v!.activities.some((a) => a.to.includes(r.key)))
      .map((r) => ({ id: r.key, title: r.name, note: r.country ? countryName(r.country) : (r.host ?? ""), group: r.outside ? "Outside Europe" : r.country ? "In Europe" : "Country still open" }))
      .sort((a, b) => GROUPS.indexOf(a.group) - GROUPS.indexOf(b.group)),
  );
  const GROUPS = ["Outside Europe", "Country still open", "In Europe"];
  const inside = $derived((v?.activities ?? []).map((a) => ({ id: a.key, title: a.app ? a.title : (SHORT[a.key] ?? a.title), to: a.to.filter((k) => recipient(k)) })));
  const out = $derived(outside.length);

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
  const fixAll = () => ask.after(() => (open = ""), `Fix what is still open in how our data is protected: ${v!.measures.filter((m) => m.fix).map((m) => m.title).join(", ")}. Do what you may do, then tell me what is left for me.`, "how our data is protected", true);
  const toFix = $derived((v?.measures ?? []).reduce((n, m) => n + (m.fix ?? 0), 0));
</script>

{#snippet record()}
  {#if v}
    <Section icon="files" title="What there is" statement="{v.activities.filter((a) => a.app).length} apps, and what I keep myself" wide>
      <ul class="all">
        {#each v.activities as a (a.key)}
          <li><button type="button" class:todo={a.says === "nobody"} onclick={() => (open = a.key)}>{@render lead(a.key, a.title, 24)}<span>{a.title}{#if a.says === "nobody"}<small>not said yet</small>{/if}</span></button></li>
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
    {@const off = v.measures.filter((m) => m.fix)}
    {@const well = v.measures.filter((m) => !m.fix)}
    <Glance says={off.length ? `${toFix === 1 ? "One thing is" : `${Word(toFix)} things are`} to fix. I start, and ask where I need you.` : "Everything is in place."}>
      {#snippet pic()}<Kept apps={v!.activities.filter((a) => a.app).map((a) => ({ title: a.title, mark: mark([a.app!, a.title]) }))} />{/snippet}
      {#snippet acts()}{#if off.length && ask.can && ask.brain}<button type="button" class="b p" onclick={fixAll}>Have them fixed</button>{/if}{/snippet}
      <div class="off">
        {#each off as m (m.title)}
          <Row icon="warn" title={m.title} href={m.page}>
            {#snippet trail()}<small>{m.fix} to fix</small>{/snippet}
          </Row>
        {/each}
      </div>
      <ul class="well">{#each well as m (m.title)}<li><Icon name="check" size={14} />{m.title}</li>{/each}</ul>
      {#snippet more()}<dl>{#each v!.measures as m (m.title)}<dt>{m.title}</dt><dd>{m.says}</dd>{/each}</dl>{/snippet}
    </Glance>
  {/if}
{/snippet}

{#snippet lead(id: string, title: string, size: number)}
  {@const a = activity(id)}{@const r = recipient(id)}
  {#if a?.app}<AppIcon {title} mark={mark([a.app, title])} {size} />
  {:else if r && mark(keysOf(r))}<AppIcon {title} mark={mark(keysOf(r))} {size} />
  {:else}<span class="own" style:--w="{size}px"><Icon name={a ? (OWN[a.key] ?? "log") : r ? KIND[r.kind] : "home"} size={Math.round(size * 0.5)} /></span>{/if}
{/snippet}

{#if aCase}
  {#key aCase}<Breach id={aCase} {admin} />{/key}
{:else if !v && failed}
  <Unread what="what is kept about people" error={failed} doing="putting the record together" onretry={load} />
{:else if !v}
  <Waiting title="Putting your record together" />
{:else}
  <Head
    title={running ? (!admin ? (running === 1 ? "Data may have got out. One case is open." : `Data may have got out. ${Word(running)} cases are open.`) : running === 1 ? "Data may have got out. One case needs you." : `Data may have got out. ${Word(running)} cases need you.`) : questions.length ? (questions.length === 1 ? "Your record is written, one answer is missing." : `Your record is written, ${Word(questions.length).toLowerCase()} answers are missing.`) : "Your record is complete."}
    sub="What your company does with people's data. I keep it up to date."
    dot={running ? "bad" : questions.length ? "warn" : ""}
    about="Data protection"
  />

  <Breaches {first} {admin} {onnavigate} onopen={(n) => (running = n)}>
    {#snippet children(cases)}
      <Front>
        {#snippet side()}
          {@render cases.alarms()}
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
        {/snippet}
        {#snippet asks()}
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
          {#if made}<div><Notice>{made} is in your downloads. Open it and print it, or send it on.</Notice></div>{/if}
          {#if makeFailed}<div><Failure error={makeFailed} doing="creating the page" onretry={make} /></div>{/if}
        {/snippet}
        <Section icon="globe" title="Where people's data goes" statement={out === 0 ? "None of it leaves" : out === 1 ? "One company outside gets some of it" : `${Word(out)} companies outside get some of it`} caption={out ? undefined : "All of it lies on your machines."} wide main>
          <Rooms {inside} {outside} {lead} onopen={(id) => (open = id)} />
        </Section>
      </Front>
      <div class="dgrid top">
        <More
          title="More"
          wide
          lines={[
            { key: "record", icon: "files", name: "What there is", is: plural(v!.activities.filter((a) => a.app).length, "app"), body: record, wide: true },
            { key: "contracts", icon: "team", name: "Who works with it for you", is: owed ? `${plural(owed, "contract")} missing` : "all under contract", tone: owed ? "warn" : undefined, body: contracts },
            { key: "measures", icon: "shield", name: "How it is protected", is: toFix ? `${toFix} to fix` : "protected", tone: toFix ? "warn" : undefined, body: measures },
            { key: "cases", icon: "warn", name: "When something goes wrong", is: cases.is, body: cases.body },
          ]}
        />
      </div>
    {/snippet}
  </Breaches>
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
  .well {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(200px, 1fr));
    gap: 10px 16px;
    margin: var(--s4) 0;
    padding: 0;
    list-style: none;
    font-size: var(--t-sm);
  }
  .well li {
    display: flex;
    align-items: center;
    gap: 10px;
  }
  .well :global(svg) {
    flex: none;
    color: var(--ok);
  }
  .own {
    display: grid;
    place-items: center;
    width: var(--w);
    height: var(--w);
    border-radius: calc(var(--w) * 0.24);
    background: var(--tint2);
    color: var(--ink);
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
