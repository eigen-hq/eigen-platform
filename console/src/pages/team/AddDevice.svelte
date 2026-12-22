<script lang="ts">
  // This computer joins the company (E-623): one line, copied here and run
  // there, and it shows up by itself. The person is signed in on this page,
  // so the line says whose computer it is; it works for one computer and an
  // hour. A system that cannot join yet hears so before anything else.
  import { api, must } from "../../lib/api/client";
  import { clock24 } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Mascot from "../../ds/Mascot.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Step from "../../ds/page/Step.svelte";
  import { titleOf, type Code, type Device } from "./devices";

  let { code = $bindable(), joined, onclose, onshow }: { code: Code | null; /** The computer that came in with this code. */ joined?: Device; onclose: () => void; onshow: (id: string) => void } = $props();

  const ua = navigator.userAgent;
  const here = /Android|iPhone|iPad/.test(ua) ? "a phone" : /Mac/.test(ua) ? "a Mac" : /Windows/.test(ua) ? "a Windows computer" : "";

  let failed = $state<unknown>(null);
  let busy = $state(false);
  async function begin() {
    busy = true;
    failed = null;
    try {
      code = must(await api.POST("/v0/me/devices/codes"));
    } catch (e) {
      failed = e;
    } finally {
      busy = false;
    }
  }
  let copied = $state("");
  async function copy() {
    try {
      await navigator.clipboard.writeText(code!.command);
      copied = "Copied";
    } catch {
      copied = "Copy failed";
    }
    setTimeout(() => (copied = ""), 1600);
  }
</script>

<Sheet title="Add a computer" icon="desktop" mid {onclose}>
  <ol class="steps">
    <Step n={1} title={here ? "Go to a computer with Linux" : "Take this computer"} note={here ? `This is ${here}, which cannot join yet. Open this page on a computer with Ubuntu, Debian, Fedora or a relative of them.` : "Ubuntu, Debian, Fedora and their relatives can join."} state={code || joined ? "done" : "now"}>
      {#if !code && !joined}
        <button class="b p" disabled={busy} onclick={begin}>{here ? "Show me the line for it" : "Get my line"}</button>
        {#if failed}<div class="tf"><Failure error={failed} doing="making the line" onretry={begin} /></div>{/if}
      {/if}
    </Step>
    <Step n={2} title="Run one line in its terminal" note={code && !joined ? "It asks for the computer's own password, then sets itself up." : ""} state={joined ? "done" : code ? "now" : "later"}>
      {#if code && !joined}
        <div class="code"><code>{code.command}</code><button class="b" onclick={copy}><Icon name={copied === "Copied" ? "check" : "copy"} />{copied || "Copy"}</button></div>
      {/if}
    </Step>
    <Step n={3} title={joined ? `${titleOf(joined)} is here` : "It shows up by itself"} note={joined ? "From now on it tells how it is, every minute." : ""} state={joined || code ? "now" : "later"}>
      {#if joined}
        <div class="wait"><Mascot mood="happy" size={36} /><button class="b p" onclick={() => onshow(joined!.id)}>Show me</button><button class="b" onclick={onclose}>Done</button></div>
      {:else if code}
        <div class="wait"><Mascot mood="think" size={36} ring /><span><b class="agentv">I look out for it …</b><small>You can close this. The line is yours alone and works for one computer until {clock24(code.expiresAt)}.</small></span></div>
      {/if}
    </Step>
  </ol>
</Sheet>

<style>
  .steps {
    margin: 0;
    padding: 0;
  }
  .wait {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  .wait small {
    display: block;
    margin-top: 2px;
    font-size: var(--t-cap);
    line-height: 1.4;
    color: var(--mute);
  }
  .code {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: center;
    gap: 8px;
  }
  .code code {
    padding: 10px 12px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-family: var(--font-mono);
    font-size: var(--t-cap);
    overflow-wrap: anywhere;
  }
  .tf {
    margin-top: var(--s3);
  }
</style>
