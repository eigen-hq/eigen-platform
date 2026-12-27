<script lang="ts">
  // An app cut off from the network, on top of its page: for a package known
  // as malicious (E-463) or for what the sensor saw it do (E-516). What was
  // found and what it does in words, then the steps out: change what it could
  // read, get a version without it, put it back. Package files, report IDs
  // and registries are for technicians, one click deeper.
  import { distinct } from "./tech";
  import { api, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import type { Change } from "../../../lib/change";
  import { again, andList, type Deploy } from "../../../lib/deploy";
  import { mark } from "../../../lib/logos";
  import { badPackages, findName, MALWARE, openFinds, registryKeys, reportUrl, type Check } from "../../../lib/malware";
  import { itemPath } from "../../../lib/route";
  import { verdictLine, type Alert } from "../../../lib/sensor";
  import { ago } from "../../../lib/time";
  import Failure from "../../../lib/ui/Failure.svelte";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import Tech from "../../../ds/page/Tech.svelte";
  import Limits from "./Limits.svelte";

  type App = components["schemas"]["App"];
  let {
    app,
    title,
    check,
    sensed,
    source,
    offered = "",
    returning = false,
    cut,
    backups = false,
    onupdate,
    onkeys,
    onbackups,
    onnavigate,
    onchange,
  }: {
    app: App;
    title: string;
    check?: Check;
    /** The sensor's alert, when the sensor cut it off. */
    sensed?: Alert;
    source?: Deploy;
    /** A newer version in the catalog, "" without one. */
    offered?: string;
    /** A change that puts it back is on its way. */
    returning?: boolean;
    /** The change that cut it off. */
    cut?: Change;
    backups?: boolean;
    onupdate: () => void;
    onkeys: () => void;
    onbackups: () => void;
    onnavigate: (href: string) => void;
    onchange: () => void;
  } = $props();

  let busy = $state(false);
  let failed = $state<unknown>("");
  let failedDoing = $state("");
  let falseOpen = $state(false);
  let reason = $state("");
  const open = $derived(openFinds(check));
  const one = $derived(open.length === 1);
  const falseAlarm = $derived(!!check?.falseAlarm);
  const backed = $derived(!!cut?.backup && cut.backup !== "none");
  const fromSource = $derived(!!source && again(source) === "read");

  async function run(doing: string, what: () => Promise<void>) {
    busy = true;
    failed = "";
    failedDoing = doing;
    try {
      await what();
      onchange();
    } catch (e) {
      failed = e;
    } finally {
      busy = false;
    }
  }
  const back = (body: { reason?: string; accepts?: string[] }) =>
    run(`putting ${title} back on the network`, async () => void must(await api.POST("/v0/apps/{name}/reconnect", { params: { path: { name: app.name } }, body })));
  const deployAgain = () =>
    run(`deploying ${title} again`, async () => {
      const next = must(await api.POST("/v0/deploys/{name}/again", { params: { path: { name: source!.name } }, body: {} }));
      onnavigate(itemPath("/deploys", next.name));
    });
  const askOps = () =>
    run("asking Ops", async () => {
      const list = open.map((f) => `${f.name} ${f.version ?? ""} (${f.ecosystem}, ${f.id})`).join(", ");
      const t = must(await api.POST("/v0/tasks", { body: { kind: "ask", app: app.name, input: `${title} is disconnected from the network because it brings ${list}, known as malicious. Which version of it comes without, and how do I get there?` } }));
      onnavigate(itemPath("/agents", t.name));
    });
  function accept(e: SubmitEvent) {
    e.preventDefault();
    if (reason.trim()) back({ reason: reason.trim(), accepts: open.map((f) => f.key) });
  }
  const said = (when?: string) => (when ? ` ${ago(when)}` : "");
  const keyOf = (what: string) => app.credentials.some((c) => what.split(" ")[0] === c.name);
</script>

{#snippet num(n: number)}<span class="mt neu ax-n">{n}</span>{/snippet}

<div class="ch"><span class="ct"><Icon name="shield" /><h2>Disconnected from the network</h2></span></div>

{#if sensed}
  <div class="ds-b"><b>It {sensed.text.short}</b><span>{returning ? "It is on its way back to the network." : `The sensor saw it ${ago(sensed.lastAt)}, and the platform disconnected ${title} at once${backed ? ", then took a backup" : ""}.`}</span></div>
  <div class="ax-card">
    <Row icon="robot" title={verdictLine(sensed)} note={sensed.reason?.split(/(?<=\.)\s+/)[0] || "What Ops makes of it"} />
  </div>
  {#if sensed.reason}<Tech cells={distinct([["What Ops found", sensed.reason]])} />{/if}
  <div class="ax-acts gap">
    <a class="b p" href={itemPath(MALWARE, sensed.name)}>See what it did and decide</a>
    {#if backups}<button class="b" onclick={onbackups}>Restore a backup</button>{/if}
  </div>
  <div class="ax-card gap"><Row icon="book" title="What to do, step by step" note="The guide: an app the sensor disconnected" href="/guide/sensor" /></div>
{:else if cut?.approval.by === "policy:sensor"}
  <div class="ds-b"><b>The sensor saw it do something no app does for its work</b><span>Reading what it was …</span></div>
{:else}
  <div class="ds-b">
    <b>{open.length ? `It brings ${badPackages(open.length)}` : falseAlarm ? "It was a false alarm" : "The malicious package is gone"}</b>
    <span>
      {#if open.length}The nightly check found it{said(check?.at)}{backed ? ", and a backup was taken right after the cut" : ""}. {check?.exposed?.length ? "Three" : "Two"} steps restore {title}.
      {:else if falseAlarm}Checked again{said(check?.at)}: no known malicious package. The platform puts it back by itself within minutes, and no password needs to change.
      {:else}What {title} runs now was checked{said(check?.at)} and brings no known malicious package. It stays off the network until an admin puts it back.{/if}
    </span>
  </div>
  {#if !open.length}
    <div class="ax-acts"><button class="b {falseAlarm ? '' : 'p'}" disabled={busy || returning} onclick={() => back({})}>{returning ? "On its way back" : falseAlarm ? "Put it back now" : "Put it back on the network"}</button></div>
  {/if}
  {#if failed}<Failure error={failed} doing={failedDoing} />{/if}

  {#if open.length}
    <div class="ax-card">
      {#each open as f (f.key)}
        <Row title={f.does} note="{findName(f)}, from {f.ecosystem}">
          {#snippet lead()}<AppIcon title={f.ecosystem} mark={mark(registryKeys(f.ecosystem))} size={32} />{/snippet}
          {#snippet trail()}{#if reportUrl(f)}<a class="lk" href={reportUrl(f)} target="_blank" rel="noopener noreferrer">Report ↗</a>{/if}{/snippet}
        </Row>
      {/each}
    </div>
    <Tech cells={distinct(open.flatMap((f) => [[`${f.name}: ${f.image ? "inside the image, in" : "brought in by"}`, f.files.join(", ")], [`${f.name}: report`, f.id]] as [string, string][]))} />
  {/if}

  {#if open.length || check?.exposed?.length}
    <div class="ax-card gap">
      {#if check?.exposed?.length}
        <Row title="Change what it could read" note="It may have sent these away before the cut. Start with the first.">
          {#snippet lead()}{@render num(1)}{/snippet}
        </Row>
        <div class="sub">
          {#each check.exposed as e, i (i)}
            <Row icon="key" title={e.what} note={e.do}>
              {#snippet trail()}{#if keyOf(e.what)}<button class="lk" onclick={onkeys}>Enter the new one ›</button>{/if}{/snippet}
            </Row>
          {/each}
        </div>
      {/if}
      {#if open.length}
        {@const n = check?.exposed?.length ? 1 : 0}
        <Row title="Get a version without it" note={fromSource ? "Deploy it again from its source; the agent can replace the package there." : offered ? `The catalog has version ${offered}.` : `Ops looks for a version without ${one ? "the package" : "the packages"}.`}>
          {#snippet lead()}{@render num(n + 1)}{/snippet}
          {#snippet trail()}
            {#if fromSource}<button class="b" disabled={busy} onclick={deployAgain}>Deploy it again</button>
            {:else if offered}<button class="b" disabled={busy} onclick={onupdate}>Update to {offered}</button>{/if}
            <button class="b {fromSource || offered ? '' : 'p'}" disabled={busy} onclick={askOps}>Ask Ops</button>
          {/snippet}
        </Row>
        <Row title="Put it back on the network" note="Here, once a version without it runs. Before that, only when you are sure the report does not fit.">
          {#snippet lead()}{@render num(n + 2)}{/snippet}
          {#snippet trail()}
            {#if returning}<span class="okm"><Icon name="check" size={13} />On its way back</span>
            {:else if !falseOpen}<button class="b" disabled={busy} onclick={() => (falseOpen = true)}>It is a false alarm</button>{/if}
          {/snippet}
        </Row>
        {#if falseOpen && !returning}
          <form class="ax-form ax-open" onsubmit={accept}>
            <label class="ax-fl">Why is {one ? findName(open[0]!) : `each of ${andList(open.map(findName))}`} safe?
              <textarea bind:value={reason} rows="2" maxlength="900" required placeholder="For example: our own package of the same name, from our own registry."></textarea>
            </label>
            <p class="ax-note">If you are wrong, it runs in the cell with all the app can read. Your name and this reason stay in the record. Agents and assistants cannot decide this.</p>
            <div class="ax-acts">
              <button class="b p" type="submit" disabled={busy || !reason.trim()}>Put it back with it</button>
              <button class="b" type="button" disabled={busy} onclick={() => (falseOpen = false)}>Cancel</button>
            </div>
          </form>
        {/if}
      {/if}
    </div>
  {/if}

  <div class="ax-card gap">
    {#if check}<Limits {check} line="What was checked, and what this check cannot see" />{/if}
    <Row icon="book" title="What to do, step by step" note="The guide: an app with a malicious package" href="/guide/malware" />
  </div>
{/if}

<style>
  .ax-n {
    font-size: var(--t-sm);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }
  .sub {
    padding-left: 44px;
  }
  .sub :global(.prow) {
    border-top: 1px dashed var(--hl);
  }
  .gap {
    margin-top: var(--s3);
  }
  .ax-open {
    padding-bottom: var(--s3);
  }
  a.b {
    text-decoration: none;
  }
  @container sec (max-width: 400px) {
    .sub {
      padding-left: 0;
    }
  }
</style>
