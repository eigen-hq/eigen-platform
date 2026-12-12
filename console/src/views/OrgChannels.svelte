<script lang="ts">
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import Button from "../lib/ui/Button.svelte";
  import Drawer from "../lib/ui/Drawer.svelte";
  import Logo from "../lib/ui/Logo.svelte";
  import GuideHelp from "./GuideHelp.svelte";

  let { admin }: { admin: boolean } = $props();
  const msg = (e: unknown) => (e instanceof Error ? e.message : String(e));

  // Warning channels (E-267): the admins' warnings also go to chat, push
  // and incident services. The API never gives a channel's URL back.
  type Channel = components["schemas"]["Channel"];
  let channels = $state<Channel[] | null>(null);
  let channelsFailed = $state("");
  async function loadChannels() {
    try {
      channels = must(await api.GET("/v0/channels"));
      channelsFailed = "";
    } catch (e) {
      channelsFailed = msg(e);
    }
  }
  const services: Record<string, string> = {
    slack: "Slack", teams: "Microsoft Teams", discord: "Discord", googlechat: "Google Chat", telegram: "Telegram", matrix: "Matrix",
    mattermost: "Mattermost", rocketchat: "Rocket.Chat", zulip: "Zulip", ntfy: "ntfy", gotify: "Gotify", pushover: "Pushover",
    pushbullet: "Pushbullet", signal: "Signal", pagerduty: "PagerDuty", opsgenie: "Opsgenie", generic: "Webhook", ifttt: "IFTTT",
  };
  const serviceName = (s: string) => services[s] ?? s;
  // Where each service's address comes from, for the form.
  const channelHints: [string, string][] = [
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
  let channelForm = $state<{ name: string; url: string } | null>(null);
  let channelNote = $state<{ text: string; bad?: boolean } | null>(null);
  // The channel a save, test or removal runs for.
  let channelBusy = $state("");
  let confirmChannel = $state("");
  async function saveChannel(e: SubmitEvent) {
    e.preventDefault();
    const f = channelForm;
    if (!f || channelBusy) return;
    const name = f.name.trim();
    channelBusy = name;
    channelNote = null;
    try {
      const c = must(await api.PUT("/v0/channels/{name}", { params: { path: { name } }, body: { url: f.url.trim() } }));
      channels = [...(channels ?? []).filter((x) => x.name !== c.name), c].sort((a, b) => a.name.localeCompare(b.name));
      channelForm = null;
      channelNote = { text: `The test message reached ${c.name}. Warnings go there too now.` };
    } catch (err) {
      channelNote = { text: msg(err), bad: true };
    } finally {
      channelBusy = "";
    }
  }
  async function testChannel(name: string) {
    if (channelBusy) return;
    channelBusy = name;
    channelNote = null;
    try {
      must(await api.POST("/v0/channels/{name}/test", { params: { path: { name } } }));
      channelNote = { text: `The test message reached ${name}.` };
    } catch (err) {
      channelNote = { text: msg(err), bad: true };
    } finally {
      channelBusy = "";
    }
  }
  async function removeChannel(name: string) {
    if (channelBusy) return;
    channelBusy = name;
    channelNote = null;
    try {
      must(await api.DELETE("/v0/channels/{name}", { params: { path: { name } } }));
      channels = (channels ?? []).filter((c) => c.name !== name);
      confirmChannel = "";
    } catch (err) {
      channelNote = { text: msg(err), bad: true };
    } finally {
      channelBusy = "";
    }
  }

  $effect(() => {
    loadChannels();
  });
</script>

<section class="sec" aria-labelledby="h-channels">
  <div class="sec-head">
    <h2 id="h-channels">Warning channels</h2>
    <span>apps or the cell that need attention, watchdogs and security events, also in chat, push and incident tools</span>
    <span class="end"><GuideHelp slug="warnings" here="/organization" {admin} /><Button kind="outline" size="sm" onclick={() => { channelForm = { name: "", url: "" }; channelNote = null; }}>Add a channel</Button></span>
  </div>
  {#if channelNote && !channelForm}<p class="note" class:fail={channelNote.bad} role="status">{channelNote.text}</p>{/if}
  {#if channelsFailed}<p class="fail" role="alert">{channelsFailed}</p>{/if}
  {#if channels}
    <ul class="list">
      {#each channels as c (c.name)}
        <li>
          <div class="person row">
            <Logo keys={[c.service]} icon="alert" size={30} title={serviceName(c.service)} />
            <span class="who"><strong>{c.name}</strong><small>{serviceName(c.service)}</small></span>
            <span class="acts">
              {#if confirmChannel === c.name}
                <Button kind="warn" size="sm" disabled={!!channelBusy} onclick={() => removeChannel(c.name)}>Remove</Button><Button kind="plain" size="sm" onclick={() => (confirmChannel = "")}>Keep</Button>
              {:else}
                <Button kind="plain" size="sm" disabled={!!channelBusy} onclick={() => testChannel(c.name)}>{channelBusy === c.name ? "Sending" : "Send a test"}</Button>
                <Button kind="plain" size="sm" onclick={() => (confirmChannel = c.name)}>Remove</Button>
              {/if}
            </span>
          </div>
        </li>
      {:else}
        <li class="empty">Warnings go by mail only. Add Slack, Teams, Discord, Telegram, ntfy, Matrix, PagerDuty or any webhook to have them there too.</li>
      {/each}
    </ul>
  {/if}
</section>

{#if channelForm}
  <Drawer title="Warning channel" onclose={() => { channelForm = null; channelNote = null; }}>
    <form class="form" onsubmit={saveChannel}>
      {#if channelNote?.bad}<p class="fail" role="alert">{channelNote.text}</p>{/if}
      <label class="field">Name<input bind:value={channelForm.name} required pattern="[a-z]([a-z0-9-]{"{"}0,38{"}"}[a-z0-9])?" placeholder="ops-chat" autocomplete="off" /></label>
      <label class="field">Webhook or service URL<input bind:value={channelForm.url} required placeholder="https://hooks.slack.com/services/..." autocomplete="off" spellcheck="false" /></label>
      <dl class="hints">
        {#each channelHints as [who, how] (who)}
          <dt>{who}</dt><dd class:mono={how.includes("://")}>{how}</dd>
        {/each}
      </dl>
      <p class="hint">The URL holds the service's token: the cell keeps it as a secret and never shows it again.</p>
      <div class="buttons">
        <Button type="submit" disabled={!!channelBusy}>{channelBusy ? "Sending a test" : "Send a test and save"}</Button>
        <Button kind="plain" onclick={() => { channelForm = null; channelNote = null; }}>Cancel</Button>
      </div>
    </form>
  </Drawer>
{/if}

<style>
  .note {
    margin: 0 0 12px;
    padding: 10px 14px;
    border-radius: var(--radius-control);
    background: var(--color-ok-tile);
    color: var(--color-ink);
  }
  .note.fail {
    background: var(--color-warn-bg);
    color: var(--color-warn-text);
  }
  .who {
    flex: 1;
    min-width: 0;
  }
  .who strong,
  .who small {
    display: block;
  }
  .who strong {
    font-weight: 500;
  }
  .who small {
    font-size: 12.5px;
    color: var(--color-text);
    overflow-wrap: anywhere;
  }
  .person {
    display: flex;
    align-items: center;
    gap: 14px;
    padding: 12px 20px;
  }
  .acts {
    flex: none;
    display: flex;
    align-items: center;
    gap: 2px;
  }
  .hints {
    display: grid;
    grid-template-columns: max-content 1fr;
    gap: 6px 14px;
    margin: 0;
    font-size: 12.5px;
  }
  .hints dt {
    color: var(--muted);
  }
  .hints dd {
    margin: 0;
    overflow-wrap: anywhere;
  }
  .hint {
    margin: 14px 0 0;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .form {
    display: grid;
    gap: 16px;
  }
  .buttons {
    display: flex;
    gap: 8px;
    margin-top: 4px;
  }
  @media (max-width: 860px) {
    .person {
      flex-wrap: wrap;
    }
    .acts {
      flex-basis: 100%;
      flex-wrap: wrap;
      margin-left: 30px;
    }
  }
  /* Phones: the name takes its own line, chips and actions go below it. */
  @media (max-width: 720px) {
    .person {
      display: grid;
      grid-template-columns: auto minmax(0, 1fr);
      align-items: start;
      gap: 8px 12px;
    }
    .person > :global(:first-child) {
      grid-column: 1;
      grid-row: 1;
    }
    .who {
      grid-column: 2;
      grid-row: 1;
      align-self: center;
    }
    .acts {
      grid-column: 2;
      justify-content: flex-start;
      margin-left: 0;
    }
    .acts {
      grid-column: 1 / -1;
      flex-wrap: wrap;
      gap: 4px 2px;
      margin-left: -10px;
    }
    .acts :global(button),
    .acts :global(a) {
      min-height: 32px;
    }
    .buttons {
      flex-wrap: wrap;
    }
  }
</style>
