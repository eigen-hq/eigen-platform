<script lang="ts">
  // Keys from outside to the cell's models (E-231), one click deeper on the
  // AI page: for a program on a laptop or another system. The cell keeps
  // only their hashes, so a new key shows once.
  import { api, ApiError, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Ghost from "../../ds/page/Ghost.svelte";
  import Row from "../../ds/page/Row.svelte";
  import { keepEscape } from "./words";
  import Notice from "../../lib/ui/Notice.svelte";
  import { toClipboard } from "../../lib/clipboard";
  import { byWhom } from "../../lib/who";
  import { dayIn } from "../../lib/time";

  let { tokensPerHour, onclose }: { tokensPerHour?: number; onclose: () => void } = $props();

  let keys = $state<components["schemas"]["ModelKey"][] | null>(null);
  let failed = $state<unknown>(null);
  async function load() {
    try {
      keys = must(await api.GET("/v0/models/keys"));
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  $effect(() => {
    load();
  });

  let name = $state<string | null>(null);
  let made = $state<components["schemas"]["ModelKeyMade"] | null>(null);
  let note = $state<{ text?: string; bad?: unknown } | null>(null);
  let busy = $state(false);
  let removing = $state("");
  async function change(run: () => Promise<string | undefined>) {
    if (busy) return;
    busy = true;
    note = null;
    try {
      const text = await run();
      if (text) note = { text };
      load();
    } catch (e) {
      note = { bad: e };
    } finally {
      busy = false;
    }
  }
  const make = () =>
    change(async () => {
      made = must(await api.POST("/v0/models/keys", { body: { name: (name ?? "").trim() } }));
      name = null;
      return undefined;
    });
  const remove = (n: string) =>
    change(async () => {
      must(await api.DELETE("/v0/models/keys/{name}", { params: { path: { name: n } } }));
      removing = "";
      if (made?.name === n) made = null;
      return `The ${n} key is removed. It stops working within a few seconds.`;
    });

  let copied = $state("");
  async function copy(what: string, value: string) {
    try {
      await toClipboard(value);
      copied = what;
    } catch {
      note = { bad: new ApiError({ error: "This browser did not let me copy", code: "copy-refused", detail: "Select the text and copy it by hand." }) };
    }
    setTimeout(() => (copied = ""), 1600);
  }
  const day = (iso: string) => new Date(iso).toLocaleDateString("en", { month: "long", day: "numeric" });
</script>

<Sheet title="Keys from outside" icon="key" wide {onclose}>
  <div {@attach keepEscape}>
    {#if tokensPerHour}<p class="sh-p">At most {tokensPerHour.toLocaleString("en")} tokens an hour each.</p>{/if}
    {#if note && name === null}{#if note.bad}<Failure error={note.bad} doing="changing the key" />{:else}<Notice>{note.text}</Notice>{/if}{/if}
    {#if made}
      {@const k = made}
      <div class="made">
        <b>The key for {k.name}</b>
        <p>I show it only now.</p>
        {#each [["Key", k.key], ["Address for Anthropic programs", k.anthropicUrl], ["Address for OpenAI-compatible programs", k.openaiUrl]] as [label, value] (label)}
          {#if value}<span class="lb">{label}</span><div class="secret"><code>{value}</code><button class="b" onclick={() => copy(label!, value)}><Icon name="copy" size={14} />{copied === label ? "Copied" : "Copy"}</button></div>{/if}
        {/each}
        <button class="b p" onclick={() => (made = null)}>I have it</button>
      </div>
    {/if}
    {#if failed}<Failure error={failed} doing="reading the keys" onretry={load} />{/if}
    {#if keys?.length}
      <div class="pcard">
        {#each keys as k (k.name)}
          <Row icon="key" title={k.name} note="{byWhom(k.by)}, {dayIn(k.created)}{k.stopped ? ' · stopped at its limit' : ''}">
            {#snippet trail()}
              {#if removing === k.name}
                <button class="b p rm" disabled={busy} onclick={() => remove(k.name)}>Remove</button><button class="b" onclick={() => (removing = "")}>Keep</button>
              {:else}
                <button class="b" onclick={() => (removing = k.name)}>Remove</button>
              {/if}
            {/snippet}
          </Row>
        {/each}
      </div>
    {/if}
    {#if name !== null}
      <form class="frm" onsubmit={(e) => (e.preventDefault(), make())}>
        {#if note?.bad}<Failure error={note.bad} doing="changing the key" />{/if}
        <label>What it is for<input bind:value={name} required pattern="[a-z]([a-z0-9\-]{'{0,38}'}[a-z0-9])?" maxlength="40" autocomplete="off" placeholder="laptop" /><small>small letters, digits and dashes</small></label>
        <div class="acts">
          <button class="b p" disabled={busy}>{busy ? "Making …" : "Make the key"}</button>
          <button type="button" class="b" onclick={() => (name = null)}>Cancel</button>
        </div>
      </form>
    {:else}
      <Ghost title="Make a key" sub="One per program, such as an editor" onclick={() => ((name = ""), (note = null))} />
    {/if}
  </div>
</Sheet>

<style>
  .made {
    display: grid;
    gap: 4px;
    justify-items: start;
    margin-bottom: var(--s4);
    padding: var(--s4);
    border-radius: var(--r-lg);
    box-shadow: inset 0 0 0 1.5px var(--ink);
    font-size: var(--t-sm);
  }
  .made > b {
    font-size: var(--t-body);
    font-weight: 600;
  }
  .made p {
    margin: 0 0 var(--s2);
    color: var(--mute);
  }
  .made .secret {
    width: 100%;
    box-sizing: border-box;
    margin: 0 0 var(--s2);
  }
  .made > .b {
    height: 32px;
    padding: 0 16px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--primary);
    color: var(--on-primary);
    font: inherit;
    font-weight: 500;
    cursor: pointer;
  }
  .lb {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .b.rm {
    background: var(--bad);
    color: #fff;
  }
</style>
