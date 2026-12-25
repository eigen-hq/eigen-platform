<script lang="ts">
  // Where warnings go (E-267), one click deeper from Settings: the admins'
  // warnings also reach chat, push and incident services. The API never
  // gives a channel's address back. And who outside notices when the whole
  // cell is silent, which it cannot tell itself (E-1054).
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { mark } from "../../lib/logos";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Row from "../../ds/page/Row.svelte";
  import { ago } from "../../lib/time";
  import Notice from "../../lib/ui/Notice.svelte";

  let { admin, mail, onmail }: { admin: boolean; /** Where their own mail goes. */ mail?: string; onmail: () => void } = $props();

  type Channel = components["schemas"]["Channel"];
  let channels = $state<Channel[] | null>(null);
  let ping = $state<components["schemas"]["Ping"]>({});
  let failed = $state<unknown>(null);
  async function load() {
    try {
      channels = must(await api.GET("/v0/channels"));
      if (admin) ping = must(await api.GET("/v0/health/ping"));
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  $effect(() => {
    load();
  });

  const services: Record<string, string> = {
    slack: "Slack", teams: "Microsoft Teams", discord: "Discord", googlechat: "Google Chat", telegram: "Telegram", matrix: "Matrix",
    mattermost: "Mattermost", rocketchat: "Rocket.Chat", zulip: "Zulip", ntfy: "ntfy", gotify: "Gotify", pushover: "Pushover",
    pushbullet: "Pushbullet", signal: "Signal", pagerduty: "PagerDuty", opsgenie: "Opsgenie", generic: "Webhook", ifttt: "IFTTT",
  };
  const serviceName = (s: string) => services[s] ?? s;
  // Where each service's address comes from, for the form.
  const hints: [string, string][] = [
    ["Slack, Discord, Google Chat, Teams, ntfy.sh", "the webhook URL the service gives, as it is"],
    ["Any other webhook", "its https URL: it gets the title and message as JSON"],
    ["Telegram", "telegram://BOT_TOKEN@telegram?chats=@channel"],
    ["Matrix", "matrix://USER:PASSWORD@HOST?rooms=!ROOM:HOST"],
    ["Mattermost", "mattermost://HOST/WEBHOOK_TOKEN"],
    ["ntfy, own server", "ntfy://HOST/TOPIC"],
    ["Gotify", "gotify://HOST/APP_TOKEN"],
    ["Pushover", "pushover://shoutrrr:API_TOKEN@USER_KEY/"],
    ["PagerDuty", "pagerduty:///INTEGRATION_KEY"],
  ];

  let form = $state<{ name: string; url: string } | null>(null);
  let said = $state("");
  let actFailed = $state<{ id: string; error: unknown; again: () => void } | null>(null);
  // The channel a save, test or removal runs for.
  let busy = $state("");
  let confirming = $state("");
  async function run(id: string, doing: () => Promise<string>) {
    if (busy) return;
    busy = id;
    said = "";
    actFailed = null;
    try {
      said = await doing();
    } catch (e) {
      actFailed = { id, error: e, again: () => run(id, doing) };
    } finally {
      busy = "";
    }
  }
  function save(e: SubmitEvent) {
    e.preventDefault();
    const f = form;
    if (!f) return;
    const name = f.name.trim();
    run("form", async () => {
      const c = must(await api.PUT("/v0/channels/{name}", { params: { path: { name } }, body: { url: f.url.trim() } }));
      channels = [...(channels ?? []).filter((x) => x.name !== c.name), c].sort((a, b) => a.name.localeCompare(b.name));
      form = null;
      return `The test message reached ${c.name}. Warnings go there too now.`;
    });
  }
  // No channel can have this name.
  const PING = " ping";
  const pingHints: [string, string][] = [
    ["healthchecks.io", "add a check and copy its ping URL"],
    ["Better Stack", "create a heartbeat and copy its URL"],
    ["Uptime Kuma", "on a machine outside this cell: add a monitor of the type Push and copy its push URL"],
    ["Any other", "one that waits for a plain GET"],
    ["How long it waits", "15 minutes or more: during an update I am silent for a while"],
  ];
  let pingUrl = $state<string | null>(null);
  function savePing(e: SubmitEvent) {
    e.preventDefault();
    const url = (pingUrl ?? "").trim();
    run(PING, async () => {
      ping = must(await api.PUT("/v0/health/ping", { body: { url } }));
      pingUrl = null;
      return `${ping.host} heard me. From now on I call it every minute, and it warns you when I go silent.`;
    });
  }
  const removePing = () =>
    run(PING, async () => {
      const host = ping.host;
      must(await api.DELETE("/v0/health/ping"));
      ping = {};
      confirming = "";
      return `I no longer call ${host}. End the check there too, or it takes my silence for a failure.`;
    });
  const test = (name: string) =>
    run(name, async () => {
      must(await api.POST("/v0/channels/{name}/test", { params: { path: { name } } }));
      return `The test message reached ${name}.`;
    });
  const remove = (name: string) =>
    run(name, async () => {
      must(await api.DELETE("/v0/channels/{name}", { params: { path: { name } } }));
      channels = (channels ?? []).filter((c) => c.name !== name);
      confirming = "";
      return `${name} gets no warnings any more.`;
    });
</script>

{#if said}<Notice>{said}</Notice>{/if}
{#if failed}<Failure error={failed} doing="reading the channels" onretry={load} />{/if}

{#if channels}
  <div class="rows">
    <Row icon="mail" title="Your mail" note={mail || "no address yet"}>
      {#snippet trail()}<button class="b" onclick={onmail}>{mail ? "Change" : "Add it"}</button>{/snippet}
    </Row>
    {#each channels as c (c.name)}
      <Row title={c.name} note={serviceName(c.service)}>
        {#snippet lead()}<AppIcon title={serviceName(c.service)} mark={mark([c.service])} size={32} />{/snippet}
        {#snippet trail()}
          {#if admin}
            {#if confirming === c.name}
              <button class="b bad" disabled={!!busy} onclick={() => remove(c.name)}>Remove</button>
              <button class="b" onclick={() => (confirming = "")}>Keep</button>
            {:else}
              <button class="b" disabled={!!busy} onclick={() => test(c.name)}>{busy === c.name ? "Sending …" : "Send a test"}</button>
              <button class="b" disabled={!!busy} aria-label="Remove {c.name}" onclick={() => (confirming = c.name)}><Icon name="x" size={12} /></button>
            {/if}
          {/if}
        {/snippet}
      </Row>
      {#if actFailed?.id === c.name}<Failure error={actFailed.error} doing="reaching {c.name}" onretry={actFailed.again} />{/if}
    {/each}
  </div>
{/if}

{#if admin}
  {#if form}
    <form class="ed" onsubmit={save}>
      {#if actFailed?.id === "form"}<Failure error={actFailed.error} doing="saving the channel" />{/if}
      <label>Name<input bind:value={form.name} required pattern={"[a-z]([a-z0-9-]{0,38}[a-z0-9])?"} placeholder="ops-chat" autocomplete="off" spellcheck="false" /></label>
      <label>Webhook or service URL<input bind:value={form.url} required placeholder="https://hooks.slack.com/services/…" autocomplete="off" spellcheck="false" /><small>Kept as a secret, never shown again.</small></label>
      <details class="hints">
        <summary><Icon name="caret" size={12} />Where the address comes from</summary>
        <dl>{#each hints as [who, how] (who)}<dt>{who}</dt><dd class:mono={how.includes("://")}>{how}</dd>{/each}</dl>
      </details>
      <div class="pact">
        <button class="b p" disabled={!!busy}>{busy === "form" ? "Sending a test …" : "Send a test and save"}</button>
        <button type="button" class="b" disabled={!!busy} onclick={() => ((form = null), (actFailed = null))}>Cancel</button>
      </div>
    </form>
  {:else}
    <button class="add" onclick={() => ((form = { name: "", url: "" }), (said = ""), (actFailed = null))}>
      <span class="plus"><Icon name="plus" size={14} /></span><span class="nm">Add a channel<small>Slack, Teams, Discord, Telegram, ntfy, Matrix, PagerDuty or any webhook</small></span>
    </button>
  {/if}

  <h4>If I go silent</h4>
  <p class="why">When the power or the internet is gone, I cannot tell you. A service outside can: I call it every minute, and it warns you when my calls stop.</p>
  {#if pingUrl !== null}
    <form class="ed" onsubmit={savePing}>
      {#if actFailed?.id === PING}<Failure error={actFailed.error} doing="calling the address" />{/if}
      <label>Ping address<input bind:value={pingUrl} required type="url" placeholder="https://hc-ping.com/…" autocomplete="off" spellcheck="false" /><small>Kept as a secret, never shown again.</small></label>
      <details class="hints">
        <summary><Icon name="caret" size={12} />Where I get one</summary>
        <dl>{#each pingHints as [who, how] (who)}<dt>{who}</dt><dd>{how}</dd>{/each}</dl>
      </details>
      <div class="pact">
        <button class="b p" disabled={!!busy}>{busy === PING ? "Calling it …" : "Call it once and save"}</button>
        <button type="button" class="b" disabled={!!busy} onclick={() => ((pingUrl = null), (actFailed = null))}>Cancel</button>
      </div>
    </form>
  {:else if ping.host}
    <Row icon="globe" title={ping.host} note={ping.error ? `did not take my last call, ${ago(ping.at)}` : ping.at ? `heard me ${ago(ping.at)}` : "hears me every minute"}>
      {#snippet trail()}
        {#if confirming === PING}
          <button class="b bad" disabled={!!busy} onclick={removePing}>Remove</button>
          <button class="b" onclick={() => (confirming = "")}>Keep</button>
        {:else}
          <button class="b" disabled={!!busy} onclick={() => ((pingUrl = ""), (said = ""), (actFailed = null))}>Change</button>
          <button class="b" disabled={!!busy} aria-label="Remove {ping.host}" onclick={() => (confirming = PING)}><Icon name="x" size={12} /></button>
        {/if}
      {/snippet}
    </Row>
    {#if ping.error}<details class="hints"><summary><Icon name="caret" size={12} />What came back</summary><p class="mono">{ping.error}</p></details>{/if}
    {#if actFailed?.id === PING}<Failure error={actFailed.error} doing="removing the ping address" onretry={actFailed.again} />{/if}
  {:else}
    <button class="add" onclick={() => ((pingUrl = ""), (said = ""), (actFailed = null))}>
      <span class="plus"><Icon name="plus" size={14} /></span><span class="nm">Add a ping address<small>healthchecks.io, Better Stack, Uptime Kuma or any other that waits for a call</small></span>
    </button>
  {/if}
{/if}

<style>
  .rows {
    margin-bottom: var(--s3);
  }
  .rows :global(.tr) {
    gap: 6px;
  }
  h4 {
    margin: var(--s5) 0 4px;
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .why {
    margin: 0 0 var(--s3);
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .hints p {
    margin: 8px 0 0;
    font-size: var(--t-cap);
    overflow-wrap: anywhere;
  }
  .b.bad {
    background: var(--bad);
    color: var(--white);
  }
  .add {
    width: 100%;
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr);
    gap: 12px;
    align-items: center;
    padding: 10px 12px;
    border: 1.5px dashed var(--line);
    border-radius: var(--r-md);
    background: none;
    color: inherit;
    font: inherit;
    font-size: var(--t-cap);
    text-align: left;
    cursor: pointer;
    transition: background var(--d1) var(--ease);
  }
  .add:hover {
    background: var(--tint-ink);
  }
  .plus {
    width: 32px;
    height: 32px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--bg-page);
  }
  .add .nm {
    font-weight: 600;
  }
  .add small {
    display: block;
    font-weight: 400;
    color: var(--mute);
  }
  .ed {
    display: grid;
    gap: 12px;
    font-size: var(--t-sm);
  }
  .ed label {
    display: grid;
    gap: 4px;
    color: var(--mute);
  }
  .ed small {
    font-size: var(--t-cap);
  }
  .ed input {
    height: 36px;
    padding: 0 12px;
    border-radius: var(--r-md);
    border: 1px solid var(--edge);
    background: var(--bg-page);
    color: var(--ink);
    font: inherit;
  }
  .ed .pact {
    margin-top: 0;
  }
  .hints summary {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: var(--t-cap);
    color: var(--mute);
    cursor: pointer;
    list-style: none;
  }
  .hints summary::-webkit-details-marker {
    display: none;
  }
  .hints summary :global(svg) {
    rotate: -90deg;
    transition: rotate var(--d1) var(--ease);
  }
  .hints[open] summary :global(svg) {
    rotate: 0deg;
  }
  dl {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: 6px 16px;
    margin: 10px 0 0;
    padding: 12px 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-size: var(--t-cap);
  }
  dt {
    color: var(--mute);
  }
  dd {
    margin: 0;
    overflow-wrap: anywhere;
  }
  .mono {
    font-family: "Geist Mono Variable", ui-monospace, monospace;
  }
</style>
