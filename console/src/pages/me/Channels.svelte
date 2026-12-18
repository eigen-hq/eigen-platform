<script lang="ts">
  // Where warnings go (E-267), one click deeper from Settings: the admins'
  // warnings also reach chat, push and incident services. The API never
  // gives a channel's address back.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { mark } from "../../lib/logos";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Row from "../../ds/page/Row.svelte";

  let { admin }: { admin: boolean } = $props();

  type Channel = components["schemas"]["Channel"];
  let channels = $state<Channel[] | null>(null);
  let failed = $state<unknown>(null);
  async function load() {
    try {
      channels = must(await api.GET("/v0/channels"));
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

<p class="says">{channels?.length ? "Warnings go by mail, and to these too." : "Warnings go by mail only. Add a chat, a push service or an incident tool to have them there too."}</p>
{#if said}<p class="said" role="status"><Icon name="check" size={14} />{said}</p>{/if}
{#if failed}<Failure error={failed} doing="reading the channels" onretry={load} />{/if}

{#if channels}
  <div class="rows">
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
      <label>Webhook or service URL<input bind:value={form.url} required placeholder="https://hooks.slack.com/services/…" autocomplete="off" spellcheck="false" /><small>It holds the service's token: the cell keeps it as a secret and never shows it again.</small></label>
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
{/if}

<style>
  .says {
    margin: 0 0 var(--s3);
    color: var(--t2);
    font-size: var(--t-sm);
  }
  .said {
    display: flex;
    gap: 8px;
    align-items: baseline;
    margin: 0 0 var(--s3);
    font-size: var(--t-sm);
  }
  .rows {
    margin-bottom: var(--s3);
  }
  .rows :global(.tr) {
    gap: 6px;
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
    border: 1px solid var(--line);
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
