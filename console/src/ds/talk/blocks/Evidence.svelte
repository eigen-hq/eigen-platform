<script lang="ts">
  // What a step of the task read (E-126), as a part of the answer's card:
  // the API says which operation it was, and the console reads it again
  // with the viewer's rights, once. A chart shows the span that ended at
  // the step, the rest the present, and the head says which; it also opens
  // the step and asks about the part. First what it shows, in words and a
  // picture; raw lines, names and the cluster's own text one tap deeper.
  import { api, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import type { Block } from "../../../lib/answerblocks";
  import { marksOf } from "../../../lib/audit";
  import { checkLine, checkState, headline, reading, type Change } from "../../../lib/change";
  import { cores, imageOf, logoKeysOf, mb, status, tight, type Container, type Pod } from "../../../lib/container";
  import type { Section } from "../../../lib/guide";
  import { readGuide } from "../../../lib/guidestate";
  import { appState } from "../../../lib/home";
  import { LANG } from "../../../lib/languages";
  import { lineOf, logQuery, yes } from "../../../lib/logtail";
  import { logoKeys, mark } from "../../../lib/logos";
  import { mailStates } from "../../../lib/mailhealth";
  import { prefs } from "../../../lib/prefs.svelte";
  import { itemPath } from "../../../lib/route";
  import { machineName, plural, textOf } from "../../../lib/text";
  import { ago, clock24, day } from "../../../lib/time";
  import { roof, series, spanMs, spans, type Span, type Usage } from "../../../lib/usage";
  import { lower } from "../../../lib/weeklog";
  import Failure from "../../../lib/ui/Failure.svelte";
  import { plain } from "../../../pages/apps/app/Events.svelte";
  import AppIcon from "../../AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import Ok from "../../page/Ok.svelte";
  import Row from "../../page/Row.svelte";
  import Tech from "../../page/Tech.svelte";
  import Bar from "../../viz/Bar.svelte";
  import ChangeRow from "./ChangeRow.svelte";
  import Frame from "./Frame.svelte";
  import Guide from "./Guide.svelte";
  import Trend from "../../viz/Trend.svelte";
  import { Act, isAdmin, missing, Reading, refused, type Props } from "./read.svelte";

  type S = components["schemas"];
  type Mark = { at: number; label: string; tone?: "agent" | "warn" | "plain" };
  type Got =
    | { kind: "usage"; usage: Usage; end: number; span: Span; marks: Mark[] }
    | { kind: "app"; app: S["App"] }
    | { kind: "pods"; pods: Pod[] }
    | { kind: "log"; lines: string[] }
    | { kind: "events"; events: S["AppEvent"][] }
    | { kind: "change"; change: Change; title: string }
    | { kind: "mail"; server: S["MailServer"] | null; preview: boolean }
    | { kind: "guide"; section: Section };

  let { b, onhide, onstep, onabout }: Props = $props();
  const admin = isAdmin();

  // An app's title as people know it; a removed app keeps its name.
  async function titleOf(name: string): Promise<string> {
    try {
      return must(await api.GET("/v0/apps/{name}", { params: { path: { name } } })).title || name;
    } catch (e) {
      if (missing(e) || refused(e)) return name;
      throw e;
    }
  }

  // A reading again of what the step read; now drops a chart's end.
  async function read(blk: Block, now: boolean): Promise<Got> {
    const r = blk.read;
    if (!r) throw new Error("The step this part shows is not in the task.");
    const p = r.params;
    const name = p.name ?? "";
    const path = { params: { path: { name } } };
    switch (r.operation) {
      case "appUsage":
      case "nodeUsage": {
        const span = (spans.find((s) => s[0] === p.range)?.[0] ?? "24h") as Span;
        // An empty end is no end: the API read up to the step.
        const at = now ? undefined : p.end || r.at;
        const params = { path: { name }, query: { range: span, ...(at ? { end: at } : {}) } };
        const app = r.operation === "appUsage";
        const [u, cs, title] = await Promise.all([
          app ? api.GET("/v0/apps/{name}/usage", { params }) : api.GET("/v0/nodes/{name}/usage", { params }),
          app ? api.GET("/v0/changes", { params: { query: { app: name } } }) : null,
          app ? titleOf(name) : name,
        ]);
        const end = at ? Date.parse(at) : Date.now();
        const from = end - spanMs(span);
        const usage = must(u);
        // Every action of the span for those who read the action record
        // (E-311); else the changes that started in it.
        const marks: Mark[] = usage.actions
          ? marksOf(usage.actions).map((m) => ({ ...m, label: `${m.label}, ${ago(new Date(m.at).toISOString())}` }))
          : (cs ? must(cs) : []).flatMap((c) => {
              const t = Date.parse(c.startedAt ?? "");
              return t >= from && t <= end ? [{ at: t, label: `${headline(c, title)}, ${ago(c.startedAt)}` }] : [];
            });
        return { kind: "usage", usage, end, span, marks };
      }
      case "getApp":
        return { kind: "app", app: must(await api.GET("/v0/apps/{name}", path)) };
      case "listPods":
        return { kind: "pods", pods: must(await api.GET("/v0/apps/{name}/pods", path)) };
      case "appLogs": {
        const text = textOf(await api.GET("/v0/apps/{name}/logs", { params: { path: { name }, query: logQuery(p) }, parseAs: "text" }));
        return { kind: "log", lines: text.split("\n").filter((l, i, all) => l || i < all.length - 1) };
      }
      case "appEvents":
        return { kind: "events", events: must(await api.GET("/v0/apps/{name}/events", path)) };
      case "getChange": {
        const change = must(await api.GET("/v0/changes/{name}", path));
        return { kind: "change", change, title: await titleOf(change.app) };
      }
      case "getMail":
        return { kind: "mail", server: must(await api.GET("/v0/mail")).ownServer ?? null, preview: false };
      case "getMailDomain":
        return { kind: "mail", server: must(await api.GET("/v0/mail/domain", { params: { query: { name } } })), preview: true };
      case "getContextEntry": {
        // The section as this release's guide has it, with this cell's values.
        const [entry, guide] = await Promise.all([api.GET("/v0/context/{id}", { params: { path: { id: p.id ?? "" } } }).then(must), readGuide()]);
        const section = guide.sections.find((s) => s.slug === entry.externalId);
        if (!section) throw new Error("This page is no longer in the guide.");
        return { kind: "guide", section };
      }
    }
    throw new Error(`This console cannot show ${r.operation} yet.`);
  }

  // Read once; the chart's switch reads the span up to now and back.
  let want = false;
  const r = new Reading(async () => ({ got: await read(b, want), now: want }), () => onhide());
  const act = new Act(r.run);
  let busy = $state(false);
  async function span(now: boolean) {
    want = now;
    busy = true;
    await r.run();
    busy = false;
  }
  // A follow-up answer may give the part another step: read that one.
  // svelte-ignore state_referenced_locally
  let readStep = b.step;
  $effect(() => {
    if (b.step === readStep) return;
    readStep = b.step;
    void r.run();
  });

  const ICONS: Partial<Record<Block["component"], IconName>> = { UsageChart: "sliders", AppState: "apps", Containers: "server", LogExcerpt: "log", Events: "info", Change: "log", MailServer: "mail", Guide: "book" };
  const name = $derived.by(() => {
    if (b.title) return b.title;
    const p = b.read?.params ?? {};
    switch (b.component) {
      case "UsageChart": {
        const what = b.figure === "memory" ? "Memory" : b.figure === "cpu" ? "Processor" : "Processor and memory";
        return b.read?.operation === "nodeUsage" ? `${what} of ${machineName(p.name ?? "")}` : what;
      }
      case "AppState":
        return "How the app stands";
      case "Containers":
        return b.container ? "Its container" : "Its containers";
      case "LogExcerpt":
        return yes(p.previous) ? "Its log, the run before" : "Its log";
      case "Events":
        return "What the cluster said";
      case "Change":
        return "The change";
      case "MailServer":
        return b.read?.operation === "getMailDomain" ? `Mail on ${p.name ?? ""}` : "The cell's mail server";
      case "Guide":
        return "From the guide";
    }
    return b.component;
  });
  // The name within a sentence: English writes it small, German nouns keep their capitals.
  const inText = $derived(LANG === "en" ? name.toLowerCase() : name);

  // A log in short: with find, the lines that have it and two around each;
  // without, the end.
  const AROUND = 2;
  const MOST = 40;
  function excerpt(lines: string[], find: string | undefined): { lines: { n: number; text: string }[]; hits: number; last: number } {
    const at = (n: number) => ({ n, text: lines[n] ?? "" });
    const f = find?.toLowerCase();
    const hits = f ? lines.flatMap((l, n) => (l.toLowerCase().includes(f) ? [n] : [])) : [];
    if (!hits.length) return { lines: lines.slice(-30).map((_, i, s) => at(lines.length - s.length + i)), hits: 0, last: -1 };
    const keep = new Set(hits.flatMap((n) => Array.from({ length: 2 * AROUND + 1 }, (_, k) => n - AROUND + k)).filter((n) => n >= 0 && n < lines.length));
    return { lines: [...keep].sort((a, z) => a - z).slice(-MOST).map(at), hits: hits.length, last: hits.at(-1)! };
  }
  // A line in pieces, the found text marked.
  function pieces(text: string, find: string | undefined): { t: string; hit: boolean }[] {
    if (!find) return [{ t: text, hit: false }];
    const out: { t: string; hit: boolean }[] = [];
    const low = text.toLowerCase();
    const f = find.toLowerCase();
    let i = 0;
    for (let j = low.indexOf(f); j >= 0; j = low.indexOf(f, i)) {
      if (j > i) out.push({ t: text.slice(i, j), hit: false });
      out.push({ t: text.slice(j, j + f.length), hit: true });
      i = j + f.length;
    }
    if (i < text.length) out.push({ t: text.slice(i), hit: false });
    return out;
  }
  // The end of a span: its time, and its day unless today.
  function until(end: number): string {
    const iso = new Date(end).toISOString();
    return new Date(end).toDateString() === new Date().toDateString() ? clock24(iso) : `${day(iso)}, ${clock24(iso)}`;
  }
  // postgres:16 from docker.io/library/postgres:16: what a person recognizes.
  const product = (c: Container) => imageOf(c).split("@")[0]!.split(":")[0]!.split("/").at(-1) || c.name;
  const MAIL: Record<string, string> = { unknown: "Not checked", trust: "Trust", mx: "Incoming mail", name: "Name and address", sts: "Secure delivery", cert: "Certificate", check: "Daily check", lists: "Blocklists" };

  // The raw part, open for people who chose technical words.
  let rawOpen = $state<boolean>();
  const raw = $derived(rawOpen ?? prefs.tech);
</script>

{#snippet more(label: string, open: boolean)}
  <button type="button" class="b sm" aria-expanded={open} onclick={() => (rawOpen = !open)}>{open ? `Hide ${label}` : `Show ${label}`}</button>
{/snippet}
{#snippet found(n: number, what: string)}
  <p class="ef">{#if n}<mark>{b.find}</mark> in {plural(n, what)}{:else}No {what} has <mark>{b.find}</mark> now{/if}</p>
{/snippet}

<div class="ev">
  <div class="eh">
    <span class="en"><Icon name={ICONS[b.component] ?? "info"} size={14} />{name}</span>
    {#if r.data?.got.kind === "usage"}
      {@const d = r.data}
      <button type="button" class="ec" class:live={d.now} disabled={busy} title={d.now ? "Show the span the agent read" : "Show the span up to now"} onclick={() => span(!d.now)}>{d.now ? "Up to now" : `Until ${until(d.got.kind === "usage" ? d.got.end : 0)}`}</button>
    {:else if b.read && b.component !== "UsageChart"}
      <span class="ec live" title="Read again now; the agent read it at {clock24(b.read.at)}"><i></i>Now</span>
    {/if}
    {#if onstep && b.step}<button type="button" class="ec" title="The step the agent read this in" onclick={() => onstep(b.step!)}>step {b.step}</button>{/if}
    {#if onabout}<button type="button" class="ec" title="Ask the agent about this" onclick={() => onabout(`About ${inText} (step ${b.step}): `)}>Ask</button>{/if}
  </div>
  {#if r.data && r.error}<Failure error={r.error} doing="reading {inText} again" onretry={r.run} />{/if}

  <Frame {r} {act} reading="reading {inText}" doing={inText} gone="What the agent read here is gone.">
    {#snippet children(d)}
      {@const g = d.got}
      {#if g.kind === "usage"}
        {@const cpu = series(g.usage, "cpu")}
        {@const memory = series(g.usage, "memory")}
        <div class="charts">
          {#if b.figure !== "memory"}
            <Trend label="Processor" points={cpu} step={g.usage.step} end={g.end} span={spanMs(g.span)} max={roof(cpu)} format={(v) => `${cores(v)} cores`} marks={g.marks} />
          {/if}
          {#if b.figure !== "cpu"}
            <Trend label="Memory" points={memory} step={g.usage.step} end={g.end} span={spanMs(g.span)} max={roof(memory)} limit={g.usage.memoryLimit} format={mb} marks={g.marks} />
          {/if}
        </div>
        {#if g.marks.length}
          <ul class="ms">{#each g.marks as m, i (i)}<li><i class={m.tone ?? "agent"}></i>{m.label}</li>{/each}</ul>
        {/if}
      {:else if g.kind === "app"}
        {@const a = g.app}
        {@const st = appState(a)}
        <Row title={a.title || a.name} note="{a.runningVersion || a.version} · {lower(st.label)}" href={itemPath("/apps", a.name)}>
          {#snippet lead()}<AppIcon title={a.title || a.name} mark={mark(logoKeys(a))} state={st.tone === "bad" ? "need" : ""} size={32} />{/snippet}
        </Row>
        {#each a.conditions.filter((c) => c.status === "False") as c (c.type)}
          <Row icon="warn" title={c.message || `Not ${c.type.toLowerCase()}`} note={c.reason ? plain(c.reason) : ""} />
        {/each}
        {#if a.mail}
          <Row icon="mail" title={a.mail.sends ? `Sends as ${a.mail.address}` : "Sends no mail"} note={a.mail.sends ? (a.mail.relay ? `Through ${a.mail.relay}` : "Delivered by the cell's mail server") : "A personal app or a copy"} />
        {/if}
        {#each a.without as w, i (i)}
          <Row icon={w.need === "mail" || w.need === "mailboxes" ? "mail" : w.need === "turn" ? "phone" : "key"} title={w.need === "mail" ? "Without mail" : w.need === "mailboxes" ? "Without the cell's mailboxes" : w.need === "turn" ? "Without a relay for calls" : `Without ${w.name ?? "a key"}`} note={w.message} />
        {/each}
        <Tech cells={a.conditions.map((c): [string, string] => [c.type, `${c.status}${c.reason ? `, ${c.reason}` : ""}${c.message ? `: ${c.message}` : ""}`])} />
      {:else if g.kind === "pods"}
        {@const list = g.pods.flatMap((pod) => pod.containers.filter((c) => !b.container || c.name === b.container).map((c) => ({ pod, c })))}
        {#each list as { pod, c } (`${pod.name}/${c.name}`)}
          {@const s = status(c)}
          <Row title={product(c)} note={[s.tone === "ok" ? "Runs" : plain(s.word), c.restarts ? `restarted ${plural(c.restarts, "time")}` : "never restarted", c.memoryUsed !== undefined ? `${mb(c.memoryUsed)}${c.memoryLimit ? ` of ${mb(c.memoryLimit)}` : ""} memory` : ""].filter(Boolean).join(" · ")}>
            {#snippet lead()}<AppIcon title={c.name} mark={mark(logoKeysOf(c))} size={32} />{/snippet}
            {#snippet trail()}{#if c.memoryLimit && c.memoryUsed !== undefined}<span class="eb"><Bar pct={(c.memoryUsed / c.memoryLimit) * 100} bad={tight(c)} label="{mb(c.memoryUsed)} of {mb(c.memoryLimit)} memory" /></span>{/if}{/snippet}
          </Row>
        {:else}
          <p class="none">{b.container ? "This container does not run now." : "No container runs now."}</p>
        {/each}
        <Tech
          cells={list.flatMap(({ pod, c }): [string, string][] => {
            // Two copies run the same container: the pod tells them apart.
            const who = list.filter((x) => x.c.name === c.name).length > 1 ? `${c.name} in ${pod.name}` : c.name;
            return [
              [`${who}: pod`, pod.name],
              [`${who}: image`, c.image],
              [`${who}: state`, `${c.state || "unknown"}${c.reason ? `, ${c.reason}` : ""}`],
              ...(c.lastExit ? [[`${who}: last exit`, `${c.lastExit.reason}, code ${c.lastExit.exitCode}, ${ago(c.lastExit.at)}`] as [string, string]] : []),
            ];
          })}
        />
      {:else if g.kind === "log"}
        {@const x = excerpt(g.lines, b.find)}
        <Row icon="log" title={b.find ? (x.hits ? `"${b.find}" in ${plural(x.hits, "line")}` : `No line has "${b.find}" now`) : "The end of the log"} note={x.hits ? `the last at ${lineOf(g.lines[x.last] ?? "").time || "an unknown time"}` : b.find ? "so these are the last lines" : plural(x.lines.length, "line")}>
          {#snippet trail()}{#if x.lines.length}{@render more("the lines", raw)}{/if}{/snippet}
        </Row>
        {#if raw && x.lines.length}
          <div class="lw mono">
            {#each x.lines as l, i (l.n)}
              {#if i && l.n !== x.lines[i - 1]!.n + 1}<div class="gap" aria-label="Lines left out"></div>{/if}
              {@const ln = lineOf(l.text)}
              <div class="ln" class:warn={ln.warn}><time>{ln.time}</time><span>{#each pieces(ln.text, b.find) as p, j (j)}{#if p.hit}<mark>{p.t}</mark>{:else}{p.t}{/if}{/each}</span></div>
            {/each}
          </div>
        {:else if !x.lines.length}
          <p class="none">The log is empty now.</p>
        {/if}
      {:else if g.kind === "events"}
        {@const f = b.find?.toLowerCase()}
        {@const hit = f ? g.events.filter((e) => `${e.reason} ${e.message}`.toLowerCase().includes(f)) : []}
        {@const list = (hit.length ? hit : g.events).slice(0, 8)}
        {#if b.find && g.events.length}{@render found(hit.length, "event")}{/if}
        {#each list as e, i (i)}
          {@const warn = e.type === "Warning"}
          <Row title={plain(e.reason)} note="{ago(e.last)}{e.count > 1 ? `, ${e.count} times` : ''}">
            {#snippet lead()}<span class="mt neu" class:ew={warn}><Icon name={warn ? "warn" : "info"} /></span>{/snippet}
          </Row>
        {:else}
          <p class="none">The cluster has nothing to say about it now.</p>
        {/each}
        <Tech cells={list.map((e, i): [string, string] => [`${i + 1}. ${e.reason}`, `${e.object}: ${e.message || "nothing more"}`])} />
      {:else if g.kind === "change"}
        <ChangeRow c={g.change} title={g.title} {act} {admin} />
        {#each g.change.checks ?? [] as k, i (i)}
          {@const ks = checkState(g.change, k)}
          <Row icon={ks.tone === "ok" ? "check" : ks.tone === "bad" ? "warn" : "info"} title={checkLine(k)} note={[ks.label, reading(k)].filter(Boolean).join(" · ")} />
        {/each}
      {:else if g.kind === "mail"}
        {#if !g.server}
          <p class="none">The cell has no mail server of its own: it sends through the admin's.</p>
        {:else}
          {@const s = g.server}
          {@const open = s.records.filter((x) => !x.set && !x.unknown).length}
          {#if g.preview}
            <Row icon={s.proven ? "check" : "key"} title={s.proven ? `${s.domain} is proven yours` : "Not proven yet"} note={s.proven ? "DNS answers with its DKIM key, so receivers trust mail from it" : "Add its DKIM record first: it proves the domain is yours"} />
            <Row icon={open ? "warn" : "check"} title={open ? `${open} of ${s.records.length} records missing` : "Every record answers"} note={open ? "If it has an SPF record already, add the address to it instead of a second one. Set MX last." : "Mail from and to the domain runs through the cell"} />
            {#if s.taken?.length}<Row icon="warn" title="Mail would reach the wrong mailbox" note="The cell would put the mail to {s.taken.join(', ')} into a mailbox that is not theirs. Give them another address first." />{/if}
            {#if s.missing?.length}<Row icon="team" title="No mailbox here yet for some" note="Once the cell takes {s.domain}, mail it sends {s.missing.join(', ')} bounces. Add their mailboxes first." />{/if}
          {:else}
            {#each mailStates(s) as m (m.key)}
              <Row icon={m.tone === "ok" ? "check" : m.tone === "warn" ? "warn" : "info"} title={MAIL[m.key] ?? (m.key.startsWith("list-") ? "Blocklist" : "Mail")} note={m.text}>
                {#snippet trail()}{#each m.links ?? [] as l (l.href)}<a class="lk" href={l.href} target="_blank" rel="noreferrer">{l.label}</a>{/each}{/snippet}
              </Row>
            {/each}
          {/if}
          {@const recs = rawOpen ?? (prefs.tech || (g.preview && open > 0))}
          <div class="pline0 er"><span class="cap2">{plural(s.records.length, "DNS record")}</span>{@render more("the records", recs)}</div>
          {#if recs}
            {#each s.records as x (x.type + x.name)}
              <Row icon={x.set ? "check" : x.unknown ? "info" : "warn"} title="{x.type} {x.name}" note={x.value}>
                {#snippet trail()}{#if x.set}<Ok text="set" />{:else}<span class="zs {x.unknown ? 'off' : 'warn'}"><i></i>{x.unknown ? "not checked" : "missing"}</span>{/if}{/snippet}
              </Row>
            {/each}
          {/if}
        {/if}
      {:else if g.kind === "guide"}
        <Guide section={g.section} />
      {/if}
    {/snippet}
  </Frame>
</div>

<style>
  /* Parts of one card stand one under the other, a line between them. */
  :global(.ev) + .ev {
    margin-top: 12px;
    padding-top: 12px;
    border-top: 1px solid var(--hl);
  }
  .eh {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    padding: 0 0 6px;
  }
  .en {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: var(--t-sm);
    font-weight: 600;
    color: var(--ink);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .en :global(svg) {
    flex: none;
    color: var(--mute);
  }
  .ec {
    flex: none;
    display: inline-flex;
    align-items: center;
    gap: 5px;
    height: 22px;
    padding: 0 8px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    color: var(--t2);
    font: inherit;
    font-size: var(--t-micro);
    font-weight: 500;
    white-space: nowrap;
  }
  button.ec {
    cursor: pointer;
    transition: background var(--d1) var(--ease), color var(--d1) var(--ease);
  }
  button.ec:hover:not(:disabled) {
    background: var(--ink);
    color: var(--bg-page);
  }
  .ec.live {
    color: var(--ok);
  }
  .ec i {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--ok);
  }
  .charts {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 240px), 1fr));
    gap: 14px 22px;
    padding: 4px 0;
  }
  .ms {
    display: flex;
    flex-wrap: wrap;
    gap: 2px 14px;
    margin: 6px 0 4px;
    padding: 0;
    list-style: none;
    font-size: var(--t-cap);
    color: var(--t2);
  }
  .ms li {
    display: inline-flex;
    align-items: center;
    gap: 7px;
  }
  .ms i {
    width: 6px;
    height: 6px;
    border-radius: 1.5px;
    transform: rotate(45deg);
    background: var(--accent);
  }
  .ms i.plain {
    background: var(--ink);
  }
  .ms i.warn {
    background: var(--warn);
  }
  .eb {
    display: block;
    width: 72px;
  }
  .mt.ew {
    color: var(--warn-ink);
  }
  .none,
  .ef {
    margin: 0;
    padding: 6px 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  mark {
    padding: 0 2px;
    border-radius: 3px;
    background: color-mix(in oklch, var(--accent) 28%, transparent);
    color: var(--ink);
  }
  .er {
    padding-top: 10px;
  }
  /* The lines themselves, on the page's tone like the app's own log. */
  .lw {
    max-height: 320px;
    margin: 4px 0;
    padding: 8px 0;
    overflow: auto;
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-size: var(--t-cap);
    line-height: 1.65;
  }
  .ln {
    display: grid;
    grid-template-columns: 84px minmax(0, 1fr);
    padding-right: 12px;
  }
  .ln time {
    padding-left: 12px;
    color: var(--mute);
    user-select: none;
  }
  .ln span {
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    color: var(--ink);
  }
  .ln.warn {
    background: color-mix(in oklch, var(--warn) 12%, transparent);
    box-shadow: inset 2px 0 0 var(--warn);
  }
  .gap {
    height: 1px;
    margin: 6px 12px;
    background: repeating-linear-gradient(90deg, var(--hl3) 0 3px, transparent 3px 7px);
  }
  @media (max-width: 520px) {
    .eh {
      flex-wrap: wrap;
    }
    .en {
      flex-basis: 100%;
    }
  }
</style>
