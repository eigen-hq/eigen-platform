<script lang="ts">
  // A client's login to a database, shown once with the ways to connect
  // per tool (E-418): under Organization for any app, on a personal app's
  // page for its owner's own devices (E-430).
  import type { components } from "../lib/api/schema";
  import { connection, engineOf, toolFor, TOOLS, type Tool } from "../lib/dbconnect";
  import Button from "../lib/ui/Button.svelte";
  import CopyValue from "../lib/ui/CopyValue.svelte";
  import Logo from "../lib/ui/Logo.svelte";
  import Segmented from "../lib/ui/Segmented.svelte";

  type Made = components["schemas"]["DatabaseClientMade"];
  let { made, title, ondone }: { made: Made; title: string; ondone: () => void } = $props();

  // The tool follows the client's name until the person picks another.
  let picked = $state<Tool | null>(null);
  let tool = $derived(picked ?? toolFor(made.name));
  let e = $derived(engineOf(made.engine));
  let from = $derived(made.public ? ", from anywhere" : made.owner ? ", from your devices in the cell's network" : ", from devices in the cell's network");
  let way = $derived(
    made.outside?.port
      ? connection(
          {
            engine: made.engine,
            host: made.public && made.outside.public ? made.outside.public : made.outside.mesh || "cell.mesh.internal",
            port: made.outside.port,
            database: made.database,
            user: made.user,
            password: made.password,
          },
          tool,
        )
      : null,
  );
</script>

<div class="token" role="status">
  <div class="token-head">
    <Logo keys={[e.logo]} title={e.name} size={30} />
    <p><strong>{made.name} logs in to {title}'s {e.name} as {made.user}.</strong> It {made.write ? "reads and changes" : "reads"} the data, always encrypted{from}. The password shows only here: copy it now.</p>
  </div>
  {#if way}
    <Segmented bind:value={() => tool, (v) => (picked = v)} options={TOOLS} label="Connect with" />
    {#if way.fields}
      <dl class="fields">
        {#each way.fields as [k, v] (k)}<dt>{k}</dt><dd><CopyValue value={v} label={k} /></dd>{/each}
      </dl>
    {:else if way.text}
      <CopyValue value={way.text} box label="connection" />
      {#if tool === "cli"}<p class="pw">Password <CopyValue value={made.password} label="password" /></p>{/if}
    {/if}
    <p class="later">{way.note}{#if tool === "fields"}{" "}A tool that connects without encryption gets "Access denied"{e.key === "mysql" ? ' or "Authentication requires secure connection"' : ""}: turn on its SSL.{/if}</p>
  {:else}
    <p class="pw">Password <CopyValue value={made.password} label="password" /></p>
    <p class="later">Opening the database for its first client: the address and the ways to connect follow here in a moment.</p>
  {/if}
  <div class="buttons"><Button kind="plain" size="sm" onclick={ondone}>Done</Button></div>
</div>

<style>
  .token {
    display: grid;
    gap: 12px;
    margin: 0 0 12px;
    padding: 14px 16px;
    border-radius: var(--radius-box);
    background: var(--color-surface);
    border: 1px solid var(--color-line);
  }
  .token p {
    margin: 0;
    color: var(--color-text);
  }
  .token strong {
    font-weight: 500;
    color: var(--color-ink);
  }
  .later {
    margin-top: 8px;
    font-size: 12.5px;
  }
  .token-head {
    display: flex;
    gap: 12px;
    align-items: flex-start;
  }
  .fields {
    display: grid;
    grid-template-columns: max-content minmax(0, 1fr);
    gap: 6px 14px;
    margin: 0;
    align-items: baseline;
  }
  .fields dt {
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .fields dd {
    margin: 0;
    min-width: 0;
  }
  .pw {
    font-size: 12.5px;
  }
  .buttons {
    display: flex;
    gap: 6px;
  }
</style>
