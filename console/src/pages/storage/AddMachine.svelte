<script lang="ts">
  // One more machine (E-44) as three steps: get one, run one line on it,
  // and it shows up by itself. The key joins one machine and works an hour;
  // the page looks for it meanwhile.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { sizeOf as big } from "../../lib/room";
  import { machineName, plural } from "../../lib/text";
  import { clock24 } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import { ask } from "../../shell/ask.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Step from "../../ds/page/Step.svelte";
  import { toClipboard } from "../../lib/clipboard";

  type S = components["schemas"];
  let { cap, join = $bindable(), joined, onclose, onshow }: { cap?: S["Capacity"]; join: S["Join"] | null; /** The machine that came in with this key. */ joined?: S["Node"]; onclose: () => void; onshow: (name: string) => void } = $props();

  const needs = $derived([cap?.add?.memory && `${big(cap.add.memory)} of memory`, cap?.add?.cpu && plural(cap.add.cpu, "core"), cap?.add?.disk && `${big(cap.add.disk)} of disk`].filter(Boolean).join(", ").replaceAll(/(?<=\d) /g, "\u00a0"));
  let failed = $state<unknown>(null);
  let busy = $state(false);
  async function begin() {
    busy = true;
    failed = null;
    try {
      join = must(await api.POST("/v0/nodes/joins"));
    } catch (e) {
      failed = e;
    } finally {
      busy = false;
    }
  }
  let copied = $state("");
  async function copy(text: string, what: string) {
    try {
      await toClipboard(text);
      copied = what;
    } catch {
      copied = `${what}-failed`;
    }
    setTimeout(() => (copied = ""), 1600);
  }
  const word = (what: string, idle: string) => (copied === what ? "Copied" : copied === `${what}-failed` ? "Copy failed" : idle);
</script>

<Sheet title="One more machine" icon="server" mid {onclose}>
  <ol class="steps">
    <Step n={1} title="Take a server" note="Rented or your own. When you order one, take Ubuntu LTS as its operating system: you pick it from a list there. It has to reach your other machines.{needs ? ` At least ${needs}.` : ''}" state={join || joined ? "done" : "now"}>
      {#if !join && !joined}
        <div class="acts">
          <button class="b p" disabled={busy} onclick={begin}>I have one</button>
          {#if ask.can}<button class="b" onclick={() => ask.open("Which server should we rent or buy as one more machine? Look up what the cell is short of.", "Machines", true)}>Help me choose</button>{/if}
        </div>
        {#if failed}<div class="tf"><Failure error={failed} doing="creating the key" onretry={begin} /></div>{/if}
      {/if}
    </Step>
    <Step n={2} title="Run one line on it" note={join && !joined ? "Open the server's window for commands, as root: most hosts have a button for it on the server's page, often called Console. Paste the first line and press Enter. When it asks for the key, paste the second one. It stays invisible, and that is right." : ""} state={joined ? "done" : join ? "now" : "later"}>
      {#if join && !joined}
        <div class="code"><code>{#each join.command.split(/(?<=\/)(?=\w)/) as part, i (i)}{part}<wbr />{/each}</code><button class="b" onclick={() => copy(join!.command, "command")}><Icon name={copied === "command" ? "check" : "copy"} />{word("command", "Copy")}</button></div>
        <div class="code"><code>{join.key}</code><button class="b" onclick={() => copy(join!.key, "key")}><Icon name={copied === "key" ? "check" : "copy"} />{word("key", "Copy key")}</button></div>
      {/if}
    </Step>
    <Step n={3} title={joined ? `${machineName(joined.name)} is here` : "It joins by itself"} note={joined ? "Apps may run on it from now on." : join ? "" : ""} state={joined || join ? "now" : "later"}>
      {#if joined}
        <div class="wait"><Mascot mood="happy" size={36} /><button class="b p" onclick={() => onshow(joined!.name)}>Show me</button><button class="b" onclick={onclose}>Done</button></div>
      {:else if join}
        <div class="wait"><Mascot mood="think" size={36} ring /><span><b class="agentv">I look out for it …</b><small>You can close this; it shows up on the page. The key works for one machine until {clock24(join.expiresAt)}.</small></span></div>
      {/if}
    </Step>
  </ol>
</Sheet>

<style>
  .steps {
    margin: 0;
    padding: 0;
  }
  .acts,
  .wait {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
  .wait {
    flex-wrap: nowrap;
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
  .code + .code {
    margin-top: 8px;
  }
  .code code {
    padding: 10px 12px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-family: var(--font-mono);
    font-size: var(--t-cap);
    overflow-wrap: break-word;
  }
  .tf {
    margin-top: var(--s3);
  }
</style>
