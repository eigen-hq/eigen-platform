<script lang="ts">
  // One thing to do at another company's site (E-1880), for who knows it
  // roughly and forgot the details: what it is for in one sentence, where,
  // the values to copy, and what the internet sees of it now. Everything
  // else is one press away. It looks by itself, so nobody has to come back
  // and say that it is done.
  import { api, must } from "../../lib/api/client";
  import { forAI, forOther, type Entry, type Step, type StepName } from "../../lib/elsewhere";
  import type { components } from "../../lib/api/schema";
  import { LANG } from "../../lib/languages";
  import { moved, upToDate } from "../../lib/visit.svelte";
  import Failure from "../../lib/ui/Failure.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import { toClipboard } from "../../lib/clipboard";
  import { ask } from "../../shell/ask.svelte";
  import { menu as keys } from "@cell/ui/keyboard";
  import Icon from "../../lib/ui/Icon.svelte";
  import { download } from "../../lib/csv";
  import { applied, signedIn } from "../../lib/api/client";
  import Row from "../../ds/page/Row.svelte";
  import Copy from "../guide/Copy.svelte";
  import Way, { PICTURED } from "./Way.svelte";

  let { step, name = "", server = "", onstate, onkey, onclose }: { step: StepName; /** The domain it is about, where it is not the platform's own. */ name?: string; /** Another server than this one, by its address. */ server?: string; onstate?: (s: Step) => void; /** Opens the form for the key to the domain's DNS. */ onkey?: (zone: string) => void; onclose?: () => void } = $props();

  let s = $state<Step>();
  let failed = $state<unknown>();
  const page = upToDate(
    async (from = api) => {
      try {
        const was = s?.state;
        s = must(await from.GET("/v0/steps-elsewhere/{step}", { params: { path: { step }, query: { name: name || undefined, server: server || undefined } } }));
        failed = undefined;
        tries++;
        onstate?.(s);
        // What the page below says about it is over as well.
        if (was && was !== "done" && s.state === "done") moved();
      } catch (e) {
        // What stands there stays right; the next look may get through.
        if (!s) failed = e;
      }
    },
    // The mail port is tried at a stranger's server, so not as often.
    { every: () => (!s?.state || s.state === "done" ? 0 : step === "mail-port" ? 60_000 : 15_000) },
  );

  const done = $derived(s?.state === "done");
  let shown = $state(false), info = $state(false), more = $state(false);
  let tries = $state(0);
  let copied = $state<"" | "ai" | "other">("");
  // Several entries at once: the platform sets them with a key to the domain's
  // DNS, or a file brings in what only adds.
  const several = $derived((s?.entries?.filter((e) => e.state && e.state !== "done").length ?? 0) > 1 && s?.step === "mail-records" && !server);
  const filed = $derived(s?.file?.trim().split("\n").length ?? 0);
  const admin = $derived(signedIn()?.role === "admin");
  const names = $derived((s?.entries ?? []).filter((e) => e.state !== "done").map((e) => e.fields[1]!.whole ?? e.fields[1]!.value));
  const zone = $derived(names.reduce((a, b) => (b.length < a.length ? b : a), names[0] ?? ""));
  let held = $state(false), waits = $state<components["schemas"]["DNSStep"][]>([]), sent = $state(false), setting = $state(false), setFailed = $state<unknown>();
  $effect(() => {
    if (several && admin) void look().catch(() => {});
  });
  async function look() {
    const dns = must(await api.GET("/v0/dns"));
    held = dns.zones.some((z) => zone === z.zone || zone.endsWith(`.${z.zone}`));
    waits = dns.records.filter((r) => (r.state === "add" || r.state === "change") && names.includes(r.name));
  }
  /** The platform holds the key: nobody has to go anywhere, so the entries stay folded. */
  const keyed = $derived(several && (sent || waits.length > 0));
  // Of several, one after the other.
  let pick = $state<number>();
  const at = $derived(pick ?? (keyed ? -1 : Math.max(0, s?.entries?.findIndex((e) => e.state !== "done") ?? 0)));
  $effect(() => (void s?.entries?.filter((e) => e.state === "done").length, (pick = undefined)));
  const wide = (e: Entry) => e.fields.some((f) => f.value.length > 60);
  export async function setAll() {
    setting = true;
    setFailed = undefined;
    try {
      await look();
      if (waits.length) applied(await api.POST("/v0/dns/records", { body: { records: waits.map((r) => ({ type: r.type, name: r.name })) } }));
      waits = [];
      sent = true;
      moved();
      page.run();
    } catch (e) {
      setFailed = e;
    } finally {
      setting = false;
    }
  }
  async function take(what: "ai" | "other") {
    more = false;
    try {
      await toClipboard(what === "ai" ? forAI(s!) : forOther(s!));
      copied = what;
    } catch {
      // Without a clipboard there is nothing to say: the values stand above.
    }
  }
</script>

{#if failed}<Failure error={failed} onretry={page.run} />
{:else if s}
  <div class="els">
    {#if PICTURED.includes(step)}<Way {s} {done} {tries} />{/if}
    {#if !done}<p class="why">{s.why}</p>{/if}

    {#if done}<div class="state good"><Notice>{s.says}</Notice>{#if !shown}<button type="button" class="lk" onclick={() => (shown = true)}>Details</button>{/if}{#if onclose}<button type="button" class="b p" onclick={onclose}>Next</button>{/if}</div>{/if}

    {#if !done || shown}
      <section class="do">
        {#if !keyed}<header>
          <h3>{s.where}{#if s.keeper}<small>probably {s.keeper}</small>{/if}</h3>
          <button type="button" class="i" class:on={info} aria-expanded={info} aria-label="Where do I find it?" title="Where do I find it?" onclick={() => (info = !info)}><Icon name="help" size={18} /></button>
        </header>{/if}
        {#if several && !shown && (keyed || !held)}
          <div class="once">
            {#if sent}<Row icon="check" title="Entered" note={s.takes} />
            {:else if keyed}<Row icon="key" title="I can enter them all" note={waits.some((r) => r.type === "MX") ? "From then on, mail to you arrives here." : "I note what stood there before."}>{#snippet trail()}<button type="button" class="b p" disabled={setting} onclick={setAll}>{setting ? "Entering …" : "Enter them"}</button>{/snippet}</Row>
            {:else if !held}
              {#if s.file}<Row icon="files" title="{filed} at once, as a file" note="if there is an import there">{#snippet trail()}<button type="button" class="b" onclick={() => download(`${zone}.zone.txt`, s!.file!, "text/plain")}>Download</button>{/snippet}</Row>{/if}
              {#if admin && onkey}<Row icon="key" title="I can enter them all" note="if your DNS provider gives you a key for updates">{#snippet trail()}<button type="button" class="b" onclick={() => onkey?.(zone)}>Connect</button>{/snippet}</Row>{/if}
            {/if}
          </div>
          {#if setFailed}<Failure error={setFailed} onretry={setAll} />{/if}
        {/if}
        {#if s.entries?.length && !s.state}
          <table><tbody>{#each s.entries as e}<tr><th>{e.for}</th><td>{e.fields[0]?.value}</td><td><Copy value={e.fields[1]?.value ?? ""} /></td></tr>{/each}</tbody></table>
        {:else if s.entries?.length}
          {#each s.entries as e, i}
            <div class="ent" class:set={e.state === "done"}>
              {#if s.entries.length > 1}<button type="button" class="nx" aria-expanded={i === at} onclick={() => (pick = i)}><i>{#if e.state === "done"}<Icon name="check" size={13} />{:else}{i + 1}{/if}</i>{e.for}</button>{/if}
              {#if i === at}
                <div class="fs" class:wide={wide(e)}>
                  {#each e.fields as f}<div class="f" class:mid={f.value.length > 12} class:long={f.value.length > 24}><Copy box brief label={f.label} value={f.value} />{#if f.whole && info}<small>With the domain: <Copy value={f.whole} /></small>{/if}</div>{/each}
                </div>
                {#if e.now?.length && !s.asks}<p class="hint">There now: <code>{e.now.join(", ")}</code></p>{/if}
                {#if e.note}<p class="hint">{e.note}</p>{/if}
              {/if}
            </div>
          {/each}
        {:else if s.bring}
          <dl class="bring">{#each s.bring as b}<div><dt>{b.label}</dt><dd>{b.like}</dd></div>{/each}</dl>
        {/if}
        {#if info}
          <div class="info">
            <p>{s.look}</p>
            <dl>
              <div><dt>Also called</dt><dd>{s.called.filter((c) => !s!.entries?.some((e) => e.fields.some((f) => f.label === c))).join(", ")}</dd></div>
              {#if s.takes}<div><dt>Takes effect</dt><dd>{s.takes}</dd></div>{/if}
            </dl>
          </div>
        {/if}
      </section>
    {/if}

    {#if !done}
      <footer>
        {#if s.state}<div class="state"><Notice kind="wait">{s.says}</Notice></div>{/if}
        <div class="help">
          {#if ask.can && ask.brain}<button type="button" class="b" onclick={() => ask.open(`Lead me through this one click at a time: ${s!.title}. Ask me first which company it is.`, s!.title, true)}><Icon name="spark" size={14} />Help me with this</button>
          {:else}<button type="button" class="b" onclick={() => take("ai")}><Icon name={copied === "ai" ? "check" : "copy"} size={14} />Question for your AI</button>{/if}
          <button type="button" class="b sq" aria-label="More help" title="More help" aria-haspopup="menu" aria-expanded={more} onclick={() => (more = !more)}><Icon name="more" size={16} /></button>
          {#if more}
            <div class="menu" role="menu" use:keys={() => (more = false)}>
              {#if ask.can && ask.brain}<button type="button" role="menuitem" onclick={() => take("ai")}>Copy the question for another AI</button>{/if}
              <button type="button" role="menuitem" onclick={() => take("other")}>Copy a message for whoever does this</button>
              {#if s.read}<a role="menuitem" href={LANG === "de" ? s.read.de : s.read.en} target="_blank" rel="noreferrer">Read on Wikipedia</a>{/if}
            </div>
          {/if}
        </div>
      </footer>
      {#if copied}<p class="hint" role="status">{copied === "ai" ? "Copied. Paste it into ChatGPT, Claude or any other." : "Copied. The values are in it."}</p>{/if}
    {/if}
  </div>
{:else}<div class="wait" aria-busy="true"></div>{/if}

<style>
  .once {
    padding-bottom: var(--s2);
    border-bottom: 1px solid var(--line);
  }
  .els {
    display: grid;
    gap: var(--s4);
    container: els / inline-size;
  }
  p,
  h3,
  dl,
  dd {
    margin: 0;
  }
  .why {
    max-width: 46ch;
    font-size: var(--t-lead);
    font-weight: 500;
    line-height: 1.4;
    text-wrap: pretty;
  }
  .do {
    display: grid;
    gap: var(--s3);
    padding: var(--s4);
    border-radius: var(--r-lg);
    background: var(--raised);
  }
  .f :global(.box) {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: center;
    gap: 2px 12px;
    margin: 0;
    padding: 10px 10px 10px 14px;
    border-radius: var(--r-md);
    background: color-mix(in oklab, var(--ink) 5%, transparent);
  }
  .f :global(.box .cap2),
  .f :global(.box code) {
    grid-column: 1;
  }
  .f :global(.box button) {
    grid-area: 1 / 2 / 3;
  }
  header,
  footer {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--s3);
  }
  h3 {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  h3 small {
    display: block;
    margin-top: 2px;
    font-size: var(--t-sm);
    font-weight: 400;
    color: var(--mute);
  }
  .i {
    display: grid;
    place-items: center;
    flex: none;
    width: 32px;
    height: 32px;
    margin: -6px;
    padding: 0;
    border: 0;
    border-radius: 50%;
    background: none;
    color: var(--mute);
    cursor: pointer;
    transition: background var(--d1) var(--ease), color var(--d1) var(--ease);
  }
  .i:hover,
  .i.on {
    background: var(--tint2);
    color: var(--ink);
  }
  .info {
    display: grid;
    gap: var(--s3);
    font-size: var(--t-sm);
    line-height: 1.5;
    color: var(--t2);
    animation: open 0.3s var(--ease);
  }
  .info p {
    max-width: 60ch;
    text-wrap: pretty;
  }
  dl {
    display: grid;
    gap: 6px;
    font-size: var(--t-sm);
  }
  dl div {
    display: grid;
    grid-template-columns: 9em minmax(0, 1fr);
    gap: 2px 12px;
  }
  dt {
    color: var(--mute);
  }
  dd {
    overflow-wrap: anywhere;
  }
  .hint {
    font-size: var(--t-sm);
    line-height: 1.5;
    color: var(--mute);
    overflow-wrap: anywhere;
  }
  .ent {
    display: grid;
    gap: 8px;
  }
  .nx {
    display: flex;
    align-items: center;
    gap: 10px;
    min-height: 32px;
    padding: 0;
    border: 0;
    background: none;
    color: var(--mute);
    font: inherit;
    font-size: var(--t-sm);
    text-align: left;
    cursor: pointer;
  }
  .nx:hover,
  .nx[aria-expanded="true"] {
    color: var(--ink);
  }
  .nx[aria-expanded="true"] {
    font-weight: 600;
  }
  .nx i {
    display: grid;
    place-items: center;
    flex: none;
    width: 22px;
    height: 22px;
    border-radius: 50%;
    background: color-mix(in oklab, var(--ink) 8%, transparent);
    font-size: var(--t-cap);
    font-style: normal;
  }
  .nx[aria-expanded="true"] i {
    background: var(--ink);
    color: var(--surface);
  }
  .set .nx i {
    background: color-mix(in oklab, var(--ok) 18%, transparent);
    color: var(--ok);
  }
  table {
    width: 100%;
    border-collapse: collapse;
    font-size: var(--t-sm);
  }
  th,
  td {
    padding: 8px 8px 8px 0;
    border-top: 1px solid var(--line);
    text-align: left;
    vertical-align: middle;
  }
  tr:first-child > * {
    border-top: 0;
  }
  th {
    font-weight: 500;
  }
  td {
    white-space: nowrap;
  }
  td:last-child {
    padding-right: 0;
    text-align: right;
  }
  .fs {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .f {
    flex: 1 1 calc(50% - 8px);
    min-width: 0;
  }
  .long {
    flex-basis: 100%;
  }
  .f small {
    display: block;
    margin: 6px 4px 0;
    font-size: var(--t-cap);
    line-height: 1.6;
    color: var(--mute);
  }
  .state {
    display: flex;
    align-items: baseline;
    gap: var(--s3);
    min-width: 0;
  }
  .state :global(.ntc) {
    margin: 0;
  }
  .good {
    align-items: center;
  }
  .good :global(.ntc) {
    align-items: center;
    font-size: var(--t-lead);
    font-weight: 500;
  }
  .good .lk {
    margin-left: auto;
  }
  .state .lk {
    font-size: var(--t-sm);
  }
  .help {
    position: relative;
    display: flex;
    flex: none;
    gap: 6px;
    margin-left: auto;
  }
  .sq {
    width: var(--h-b);
    padding: 0;
    justify-content: center;
  }
  .menu {
    position: absolute;
    right: 0;
    bottom: calc(100% + 6px);
    z-index: 2;
    display: grid;
    width: max-content;
    max-width: calc(100cqi - 16px);
    padding: 6px;
    border-radius: var(--r-lg);
    background: var(--raised);
    box-shadow: 0 0 0 1px var(--line), 0 12px 36px rgb(0 0 0 / 0.22);
    transform-origin: right bottom;
    animation: open 0.2s var(--ease);
  }
  .menu > * {
    min-height: 40px;
    padding: 0 12px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    color: var(--ink);
    font: inherit;
    font-size: var(--t-sm);
    line-height: 40px;
    text-align: left;
    text-decoration: none;
    cursor: pointer;
  }
  .menu > *:hover {
    background: var(--tint2);
  }
  @keyframes open {
    from {
      opacity: 0;
      translate: 0 4px;
    }
  }
  .wait {
    min-height: 420px;
  }
  @container els (max-width: 460px) {
    .mid {
      flex-basis: 100%;
    }
    footer {
      flex-direction: column;
      align-items: stretch;
    }
    .help > .b:first-child {
      flex: 1;
      justify-content: center;
    }
    .help {
      margin: 0;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .info,
    .menu {
      animation: none;
    }
  }
</style>
