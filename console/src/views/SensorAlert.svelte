<script lang="ts">
  // One alert of the sensor (E-516 to E-518): what the app did, why that
  // matters, what the platform and Ops did, and the decision only an admin
  // takes: let it run again, allow it for good, cut it off, or call it
  // harmless. The ask box has the alert as its context.
  import { untrack } from "svelte";
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { itemPath } from "../lib/route";
  import { headline, MAY, RULE_ICON, STATE, verdictLine, withRule, type Alert, type Rule } from "../lib/sensor";
  import { plural } from "../lib/text";
  import { ago } from "../lib/time";
  import Button from "../lib/ui/Button.svelte";
  import Drawer from "../lib/ui/Drawer.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import Logo from "../lib/ui/Logo.svelte";
  import Tag from "../lib/ui/Tag.svelte";
  import Tile from "../lib/ui/Tile.svelte";
  import Composer from "./Composer.svelte";

  let {
    name,
    allowed = [],
    onclose,
    onchange,
  }: {
    name: string;
    /** What the alert's app may do for good. */
    allowed?: Rule[];
    onclose: () => void;
    onchange: () => Promise<void>;
  } = $props();

  let a = $state<Alert | null>(null);
  // The app, for its logo and whether it keeps backups.
  let app = $state<components["schemas"]["App"] | null>(null);
  let others = $state<Alert[]>([]);
  let gone = $state(false);
  let failed = $state("");
  let busy = $state(false);
  let done = $state("");
  // What asks for a second look before it happens.
  let sure = $state<"" | "back" | "allow" | "cut">("");

  async function load() {
    const r = await api.GET("/v0/alerts/{name}", { params: { path: { name } } });
    if (r.response.status === 404) {
      gone = true;
      return;
    }
    const d = must(r);
    [a, others, gone] = [d.alert, d.others, false];
    const x = await api.GET("/v0/apps/{name}", { params: { path: { name: d.alert.app } } });
    app = x.data ?? null;
  }
  // A new alert starts afresh. The page hands the name over again each
  // time it reloads: only another name counts here.
  let shown = "";
  $effect(() => {
    if (name === shown) return;
    shown = name;
    untrack(() => {
      sure = done = failed = "";
      load().catch((e) => (failed = e instanceof Error ? e.message : String(e)));
    });
  });

  async function act(what: (x: Alert) => Promise<string>) {
    if (!a) return;
    busy = true;
    failed = "";
    try {
      done = await what(a);
      sure = "";
      await Promise.all([load(), onchange()]);
    } catch (e) {
      failed = e instanceof Error ? e.message : String(e);
    } finally {
      busy = false;
    }
  }
  const of = (x: Alert) => ({ params: { path: { name: x.app } } });
  const reconnect = async (x: Alert) => void must(await api.POST("/v0/apps/{name}/reconnect", { ...of(x), body: {} }));
  const allow = async (x: Alert, on: boolean) => void must(await api.PUT("/v0/apps/{name}/sensor", { ...of(x), body: { allowed: withRule(allowed, x.rule, on) } }));
  const backed = $derived(!!app?.lastBackup);
  const decide = async (x: Alert, verdict: "harmless" | "malicious") => void must(await api.POST("/v0/alerts/{name}/decide", { params: { path: { name: x.name } }, body: { verdict } }));

  const back = () => act(async (x) => (await reconnect(x), `${x.title} goes back on the network within a minute.`));
  const allowGood = () =>
    act(async (x) => {
      await allow(x, true);
      if (x.state === "cut") await reconnect(x);
      return `${x.title} may ${MAY[x.rule]} from now on${x.state === "cut" ? ", and goes back on the network within a minute" : ""}.`;
    });
  const takeBack = () => act(async (x) => (await allow(x, false), `The sensor watches ${x.title} for it again.`));
  const cutOff = () => act(async (x) => (await decide(x, "malicious"), `${x.title} goes off the network within a minute. A backup is taken when it has backups.`));
  const harmless = () => act(async (x) => (await decide(x, "harmless"), "Sorted out. It stays with your name."));

  // The way of the alert, left to right: seen, what the platform did, Ops, you.
  const phases = $derived.by(() => {
    if (!a) return [];
    const ops = a.state === "sorting" || (a.state === "cut" && !a.verdict);
    return [
      { icon: RULE_ICON[a.rule], tone: "warn" as const, pulse: false, label: "Seen", sub: a.count > 1 ? `${plural(a.count, "time")}, last ${ago(a.lastAt)}` : ago(a.lastAt) },
      a.cut
        ? { icon: "shield" as const, tone: "warn" as const, pulse: false, label: "Cut off", sub: a.decidedBy && a.verdict === "malicious" ? `by ${a.decidedBy}` : a.rule === "shell" || a.rule === "new-program" ? "after Ops found it malicious" : "by the platform, at once" }
        : { icon: "shield" as const, tone: "neutral" as const, pulse: false, label: "Left running", sub: "no app needs a cut for this" },
      { icon: "agents" as const, tone: "agent" as const, pulse: ops, label: a.decidedBy ? "Decided" : ops ? "Ops looks" : "Ops sorted it", sub: a.decidedBy ? `by ${a.decidedBy}` : a.verdict ? { harmless: "harmless", malicious: "malicious", unsure: "unsure" }[a.verdict] : "now" },
      {
        icon: "user" as const,
        tone: a.state === "cut" || a.state === "unsure" ? ("warn" as const) : ("ok" as const),
        pulse: false,
        label: { cut: "You decide", unsure: "You decide", sorting: "You may decide", harmless: "Nothing to do", back: "Put back", allowed: "Allowed" }[a.state],
        sub: { cut: "how it comes back", unsure: "whether it runs", sorting: "or wait for Ops", harmless: "it stays here 90 days", back: "on the network again", allowed: "for good" }[a.state],
      },
    ];
  });
  const suggestions = $derived(
    a
      ? [
          { text: `Is this normal for ${a.title}?`, icon: "help" as const },
          { text: a.state === "cut" ? "What could it have reached before the cut?" : "What would cutting it off break?", icon: "shield" as const },
          { text: "Which backup is from before it started?", icon: "restore" as const },
        ]
      : [],
  );
</script>

<Drawer title={a ? headline(a) : gone ? "This alert is gone" : "Reading the alert"} subtitle={a ? verdictLine(a) : gone ? "An alert stays 90 days after it was last seen, and goes with its app." : ""} {onclose}>
  {#snippet lead()}{#if a}<Logo app={app ?? { name: a.app }} title={a.title} size={40} />{:else}<Tile icon="eye" size={40} />{/if}{/snippet}
  {#if a}
    <ol class="phases" aria-label="What happened so far">
      {#each phases as p, i (i)}
        <li>
          <Tile icon={p.icon} tone={p.tone} pulse={p.pulse} size={32} />
          <span><strong>{p.label}</strong><small>{p.sub}</small></span>
        </li>
      {/each}
    </ol>

    <section>
      <h3>What it did</h3>
      <p>{a.text.did}</p>
      {#if a.command || a.connection || a.file}
        <div class="seen">
          {#if a.command}<code class="mono">{a.command}</code>{/if}
          {#if a.connection}<span><Icon name="out" size={13} stroke={2} />to <span class="mono">{a.connection}</span></span>{/if}
          {#if a.file}<span><Icon name="file" size={13} stroke={2} /><span class="mono">{a.file}</span></span>{/if}
        </div>
      {/if}
    </section>
    <section>
      <h3>Why it matters</h3>
      <p>{a.text.why}</p>
    </section>
    <section>
      <h3>{a.decidedBy ? "What you decided" : "What Ops found"}</h3>
      {#if a.reason}
        <p>{a.reason}</p>
      {:else}
        <p>Ops reads the app's logs, its recent changes and what it usually runs, and says what it makes of this, usually within a few minutes.</p>
      {/if}
      {#if a.task}<a class="go" href={itemPath("/agents", a.task)}>{a.reason ? "Answer Ops, or see what it checked" : "Follow Ops"}<Icon name="right" size={13} stroke={2} /></a>{/if}
    </section>

    <section class="decide" aria-label="Your decision">
      {#if done}<p class="done" role="status"><Icon name="check" size={15} stroke={2.2} />{done}</p>{/if}
      {#if failed}<p class="fail" role="alert">{failed}</p>{/if}
      {#if sure === "back"}
        <h3>Let it run again?</h3>
        <p>{a.title} reaches the network again, as before. If it does this again, the sensor cuts it off again.{a.verdict === "malicious" ? " Ops found it malicious: restoring a backup from before it started is the safer way." : ""}</p>
        <div class="act"><Button kind={a.verdict === "malicious" ? "warn" : "primary"} disabled={busy} onclick={back}>Let it run again</Button><Button kind="plain" disabled={busy} onclick={() => (sure = "")}>Cancel</Button></div>
      {:else if sure === "allow"}
        <h3>Allow it for good?</h3>
        <p>{a.title} may {MAY[a.rule]} from now on: the sensor keeps no alert of it for this app and never cuts it off for it. Other apps are watched as before.{a.state === "cut" ? " It goes back on the network now." : ""} You can take it back under Malware protection.</p>
        <div class="act"><Button disabled={busy} onclick={allowGood}>Allow it for good</Button><Button kind="plain" disabled={busy} onclick={() => (sure = "")}>Cancel</Button></div>
      {:else if sure === "cut"}
        <h3>Cut it off?</h3>
        <p>Nobody opens {a.title}, and it reaches nothing outside its own database and files, until you put it back. Its data stays as it is, and a backup is taken when it has backups.</p>
        <div class="act"><Button kind="warn" disabled={busy} onclick={cutOff}>Cut it off</Button><Button kind="plain" disabled={busy} onclick={() => (sure = "")}>Cancel</Button></div>
      {:else if a.state === "cut"}
        <h3>Decide how it comes back</h3>
        <p>
          {#if a.verdict === "harmless"}Ops found it harmless. If you agree, let it run again, or allow it for good when {a.title} does this for its work.
          {:else}It stays off the network until you put it back. Its data is untouched. If it did this on its own, {backed ? `restore a backup from before ${ago(a.firstAt)}, update it, or remove it` : "update it or remove it on its page: it keeps no backups"}.{/if}
        </p>
        <div class="act">
          {#if a.verdict === "harmless"}
            <Button disabled={busy} onclick={() => (sure = "back")}>Let it run again</Button>
            <Button kind="outline" disabled={busy} onclick={() => (sure = "allow")}>Allow it for good</Button>
            <Button kind="plain" href={itemPath("/apps", a.app)}>Open {a.title}</Button>
          {:else}
            {#if backed}<Button href={`${itemPath("/apps", a.app)}#h-backups`}><Icon name="restore" size={14} stroke={2} />Restore a backup</Button>
            {:else}<Button href={itemPath("/apps", a.app)}>Open {a.title}</Button>{/if}
            <Button kind="outline" disabled={busy} onclick={() => (sure = "back")}>Let it run again</Button>
            <Button kind="plain" disabled={busy} onclick={() => (sure = "allow")}>Allow it for good</Button>
          {/if}
        </div>
      {:else if a.state === "allowed"}
        <p>{a.title} may {MAY[a.rule]} for good. The sensor keeps no alert of it for this app.</p>
        <div class="act"><Button kind="outline" disabled={busy} onclick={takeBack}>Watch it for this again</Button></div>
      {:else if a.state === "back"}
        <p>An admin put {a.title} back on the network. If it does this again, the sensor cuts it off again.</p>
        <div class="act"><Button kind="outline" disabled={busy} onclick={() => (sure = "allow")}>Allow it for good</Button></div>
      {:else}
        <h3>{a.state === "unsure" ? "Ops could not judge it" : a.state === "sorting" ? "Ops looks at it now" : "Nothing to do"}</h3>
        <p>
          {#if a.state === "harmless"}It still runs, and nothing waits for you. If {a.title} does this for its work, allow it for good, and the sensor stops telling about it.
          {:else}It still runs. Cut it off if you do not trust it, or say it is harmless.{a.state === "sorting" ? " You can decide before Ops does." : ""}{/if}
        </p>
        <div class="act">
          {#if a.state === "harmless"}
            <Button kind="outline" disabled={busy} onclick={() => (sure = "allow")}>Allow it for good</Button>
            <Button kind="plain" disabled={busy} onclick={() => (sure = "cut")}>Cut it off anyway</Button>
          {:else}
            <Button kind="warn" disabled={busy} onclick={() => (sure = "cut")}>Cut it off</Button>
            <Button kind="outline" disabled={busy} onclick={harmless}>It is harmless</Button>
            <Button kind="plain" disabled={busy} onclick={() => (sure = "allow")}>Allow it for good</Button>
          {/if}
        </div>
      {/if}
    </section>

    <Composer
      app={a.app}
      title={a.title}
      big={false}
      {suggestions}
      context={{ label: headline(a), note: `Asked from the console about alert ${a.name} of the sensor (getAlert): rule ${a.rule}, ${STATE[a.state].label.toLowerCase()}.` }}
    />

    <section>
      <h3>Details</h3>
      <dl>
        <div><dt>Program</dt><dd class="mono">{a.program}</dd></div>
        {#if a.command}<div><dt>Command line</dt><dd class="mono">{a.command}</dd></div>{/if}
        {#if a.parent}<div><dt>Started by</dt><dd class="mono">{a.parent}</dd></div>{/if}
        {#if a.file}<div><dt>File</dt><dd class="mono">{a.file}</dd></div>{/if}
        {#if a.connection}<div><dt>Connection</dt><dd class="mono">{a.connection}</dd></div>{/if}
        <div><dt>Seen in</dt><dd>{a.sandboxed ? "its sandbox" : "its container"}{#if a.pod}, <span class="mono">{a.pod}</span>{/if}</dd></div>
        <div><dt>First seen</dt><dd>{ago(a.firstAt)}{a.count > 1 ? `, ${plural(a.count, "time")} since` : ""}</dd></div>
        {#if a.cut}<div><dt>Cut off in</dt><dd><a class="mono" href={itemPath("/changes", a.cut)}>{a.cut}</a></dd></div>{/if}
        <div><dt>Rule</dt><dd><Tag mono>{a.rule}</Tag></dd></div>
      </dl>
    </section>

    {#if others.length}
      <section>
        <h3>More of {a.title}</h3>
        <ul class="others">
          {#each others as o (o.name)}
            <li>
              <a href={itemPath("/malware", o.name)}>
                <Icon name={RULE_ICON[o.rule]} size={15} stroke={1.9} />
                <span>{o.text.short}</span>
                <Tag tone={STATE[o.state].tone}>{STATE[o.state].label}</Tag>
                <time datetime={o.lastAt}>{ago(o.lastAt)}</time>
              </a>
            </li>
          {/each}
        </ul>
      </section>
    {/if}
  {:else if gone}
    <p>When the app does it again, a new alert shows up under Malware protection.</p>
  {:else if failed}
    <p class="fail" role="alert">{failed}</p>
  {/if}
</Drawer>

<style>
  section {
    display: grid;
    gap: 6px;
  }
  h3,
  p,
  dl,
  dd {
    margin: 0;
  }
  h3 {
    font-size: 14px;
    font-weight: 500;
    color: var(--color-ink);
  }
  p {
    font-size: 14px;
    color: var(--color-text);
    overflow-wrap: anywhere;
  }
  /* Seen, what the platform did, Ops, you: connected, the last one marked. */
  .phases {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .phases li {
    position: relative;
    display: grid;
    justify-items: start;
    gap: 8px;
    padding-right: 10px;
  }
  .phases li:not(:last-child)::after {
    content: "";
    position: absolute;
    top: 16px;
    left: 40px;
    right: 6px;
    border-top: 1px dashed var(--color-line);
  }
  .phases strong,
  .phases small {
    display: block;
    overflow-wrap: anywhere;
  }
  .phases strong {
    font-size: 13.5px;
    font-weight: 500;
    color: var(--color-ink);
  }
  .phases small {
    font-size: 12.5px;
    color: var(--color-text);
  }
  .seen {
    display: grid;
    gap: 6px;
    margin-top: 4px;
    padding: 12px 14px;
    border-radius: var(--radius-box);
    background: var(--color-surface-2);
    border: 1px solid var(--color-hairline);
    font-size: 13px;
    color: var(--color-text);
  }
  .seen code {
    color: var(--color-ink);
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  .seen > span {
    display: flex;
    align-items: center;
    gap: 6px;
    overflow-wrap: anywhere;
  }
  .decide {
    gap: 12px;
    padding: 18px 20px;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-box);
    background: var(--color-surface-2);
  }
  .act {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .done {
    display: flex;
    gap: 8px;
    color: var(--color-ok);
  }
  .done > :global(svg) {
    flex: none;
    margin-top: 2px;
  }
  dl > div {
    display: grid;
    grid-template-columns: 110px minmax(0, 1fr);
    gap: 12px;
    padding: 8px 0;
    font-size: 13.5px;
  }
  dl > div + div {
    border-top: 1px solid var(--color-hairline);
  }
  dt {
    color: var(--color-muted);
  }
  dd {
    min-width: 0;
    color: var(--color-ink);
    overflow-wrap: anywhere;
  }
  dd a {
    color: inherit;
  }
  .others {
    display: grid;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .others a {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto auto;
    align-items: center;
    gap: 10px;
    padding: 8px 0;
    font-size: 13.5px;
    color: var(--color-text);
    text-decoration: none;
  }
  .others li + li a {
    border-top: 1px solid var(--color-hairline);
  }
  .others a:hover span {
    color: var(--color-ink);
  }
  .others time {
    font-size: 12.5px;
    color: var(--color-muted);
  }
  @media (max-width: 520px) {
    .phases {
      grid-template-columns: repeat(2, minmax(0, 1fr));
      gap: 16px 0;
    }
    .phases li:nth-child(2)::after {
      display: none;
    }
    .others a {
      grid-template-columns: auto minmax(0, 1fr) auto;
    }
    .others time {
      display: none;
    }
  }
</style>
