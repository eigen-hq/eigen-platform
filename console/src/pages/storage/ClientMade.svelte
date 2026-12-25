<script lang="ts">
  // A tool's new login to a database (E-418), shown once: who logs in, the
  // ways to connect per tool, each value with a copy button. The password
  // is only here; the address follows once the database opened for it.
  import type { components } from "../../lib/api/schema";
  import { connection, engineOf, toolFor, TOOLS, type Tool } from "../../lib/dbconnect";
  import { mark } from "../../lib/logos";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import { toClipboard } from "../../lib/clipboard";

  let { made, title, ondone }: { made: components["schemas"]["DatabaseClientMade"]; title: string; ondone: () => void } = $props();

  // The tool follows the client's name until the person picks another.
  let picked = $state<Tool | null>(null);
  const tool = $derived(picked ?? toolFor(made.name));
  const e = $derived(engineOf(made.engine));
  const from = $derived(made.public ? "from anywhere" : made.owner ? "from your devices in the cell's network" : "from the cell's network");
  const way = $derived(
    made.outside?.port
      ? connection({ engine: made.engine, host: made.public && made.outside.public ? made.outside.public : made.outside.mesh || "cell.mesh.internal", port: made.outside.port, database: made.database, user: made.user, password: made.password }, tool)
      : null,
  );

  let copied = $state("");
  async function copy(text: string, what: string) {
    try {
      await toClipboard(text);
      copied = what;
    } catch {
      copied = `${what}-failed`; // the value stays selectable
    }
    setTimeout(() => (copied = ""), 1600);
  }
</script>

{#snippet value(v: string, what: string, box = false)}
  <span class="val" class:box>
    <code>{v}</code>
    <button type="button" class="cp" aria-label="Copy {what}" onclick={() => copy(v, what)}>
      {#if copied === what}<Icon name="check" size={14} />{:else}<Icon name="copy" size={14} />{/if}
    </button>
  </span>
{/snippet}

<div class="made" role="status">
  <Row title={`${made.name} logs in to ${title}`} note={`as ${made.user}, ${made.write ? "reads and changes" : "reads"} the data, always encrypted, ${from}`}>
    {#snippet lead()}<AppIcon title={e.name} mark={mark([e.logo])} size={32} />{/snippet}
  </Row>
  <p class="warn"><Icon name="key" size={14} /><span>The password shows only here. Copy it now.</span></p>
  {#if way}
    <Seg bind:value={() => tool, (v) => (picked = v)} options={TOOLS.map(([k, t]) => [k, t] as [Tool, string])} label="Connect with" />
    {#if way.fields}
      <dl>
        {#each way.fields as [k, v] (k)}<dt>{k}</dt><dd>{@render value(v, k)}</dd>{/each}
      </dl>
    {:else if way.text}
      {@render value(way.text, "connection", true)}
      {#if tool === "cli"}<dl><dt>Password</dt><dd>{@render value(made.password, "password")}</dd></dl>{/if}
    {/if}
    <p class="hint">{way.note}{#if tool === "fields"}{" "}A tool without encryption gets "Access denied"{e.key === "mysql" ? ' or "Authentication requires secure connection"' : ""}: turn on its SSL.{/if}</p>
  {:else}
    <dl><dt>Password</dt><dd>{@render value(made.password, "password")}</dd></dl>
    <p class="hint">Opening the database for its first tool: the address and the ways to connect follow here in a moment.</p>
  {/if}
  {#if copied.endsWith("-failed")}<p class="hint">Copying did not work here; select the value and copy it by hand.</p>{/if}
  <div class="pact"><button class="b" onclick={ondone}>Done</button></div>
</div>

<style>
  .made {
    display: grid;
    gap: 10px;
    margin: 8px 0;
    padding: 4px 16px 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .warn,
  .hint {
    display: flex;
    align-items: baseline;
    gap: 6px;
    margin: 0;
    font-size: var(--t-cap);
    line-height: 1.45;
    color: var(--mute);
  }
  .warn {
    color: var(--ink);
    font-weight: 500;
  }
  dl {
    display: grid;
    grid-template-columns: max-content minmax(0, 1fr);
    gap: 6px 14px;
    align-items: center;
    margin: 0;
  }
  dt {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  dd {
    margin: 0;
    min-width: 0;
  }
  .val {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
  }
  .val.box {
    padding: 8px 8px 8px 12px;
    border-radius: var(--r-md);
    background: var(--surface);
  }
  code {
    flex: 1;
    min-width: 0;
    font-family: var(--mono);
    font-size: var(--t-cap);
    overflow-wrap: anywhere;
    user-select: all;
  }
  .cp {
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    flex: none;
    border: 0;
    border-radius: 50%;
    background: var(--surface);
    color: var(--mute);
    cursor: pointer;
  }
  .cp:hover {
    color: var(--ink);
  }
  .pact {
    margin-top: 0;
  }
</style>
