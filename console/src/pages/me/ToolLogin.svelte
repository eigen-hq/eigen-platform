<script lang="ts">
  // The company's registration with a maker (E-1602), once and for everyone:
  // open its page, enter our address there, paste what it shows. The secret
  // goes to the API and is never shown again.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { mark } from "../../lib/logos";
  import { names } from "../../lib/clients";
  import Failure from "../../lib/ui/Failure.svelte";
  import { ask } from "../../shell/ask.svelte";
  import { moment } from "../../shell/moment.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Copy from "../guide/Copy.svelte";
  import Step from "./Step.svelte";

  type S = components["schemas"];
  let { maker, back, opens, onclose, onchange }: { maker: S["ToolLogin"]; /** The redirect address to enter there. */ back: string; /** The tools it lets people connect. */ opens: string[]; onclose: () => void; onchange: (all: S["MyTools"]) => void } = $props();

  let clientId = $state("");
  let clientSecret = $state("");
  let busy = $state(false);
  let failed = $state<unknown>(null);
  async function keep() {
    busy = true;
    failed = null;
    try {
      const all = must(await api.PUT("/v0/tool-logins/{name}", { params: { path: { name: maker.name } }, body: { clientId: clientId.trim(), clientSecret: clientSecret.trim() } }));
      moment.show("happy");
      onclose();
      onchange(all);
    } catch (e) {
      failed = e;
    } finally {
      busy = false;
    }
  }
  function help() {
    ask.open(`How do I register our company with ${maker.title} so that everyone can connect ${names(opens)}?`, "Connected tools", true);
    onclose();
  }
</script>

{#snippet lead()}<AppIcon title={maker.title} mark={mark([maker.name, maker.title])} size={32} />{/snippet}

<Sheet title="Set up {maker.title}" icon="tools" {lead} mid asks={false} {onclose}>
  <p class="sh-p">Once, in about five minutes. Then everyone here can connect {names(opens)} with their own account.</p>
  <ol class="steps">
    <Step n={1} title="Create an app for your company at {maker.title}">
      <span class="acts">
        <a class="b" href={maker.page} target="_blank" rel="noopener"><Icon name="go" size={14} />Open {maker.title}</a>
        {#if ask.can}<button type="button" class="b" onclick={help}><Icon name="chat" size={14} />Show me how</button>{:else}<a class="b" href="/guide/own-tools">Every step</a>{/if}
      </span>
    </Step>
    {#if !maker.filled}<Step n={2} title="Enter this as the redirect address there"><Copy value={back} /></Step>{/if}
    <Step n={maker.filled ? 2 : 3} title="Paste what {maker.title} shows you">
      <form class="frm" onsubmit={(e) => (e.preventDefault(), keep())}>
        <label>Client ID<input bind:value={clientId} required maxlength="1000" autocomplete="off" disabled={busy} /></label>
        <label>Client secret<input type="password" bind:value={clientSecret} required maxlength="1000" autocomplete="new-password" disabled={busy} /></label>
        {#if failed}<Failure error={failed} doing="saving this" onretry={keep} />{/if}
        <div class="acts"><button class="b p" disabled={busy || !clientId.trim() || !clientSecret.trim()}>{busy ? "Saving …" : "Save"}</button></div>
      </form>
    </Step>
  </ol>
</Sheet>

<style>
  .acts {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
</style>
