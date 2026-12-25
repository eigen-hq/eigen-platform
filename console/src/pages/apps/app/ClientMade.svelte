<script lang="ts">
  // A program's new login to a database, shown once with the ways to
  // connect per tool (E-418, E-431).
  import type { components } from "../../../lib/api/schema";
  import { connection, engineOf, toolFor, TOOLS, type Tool } from "../../../lib/dbconnect";
  import { mark } from "../../../lib/logos";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Copy from "./Copy.svelte";

  type Made = components["schemas"]["DatabaseClientMade"];
  let { made, title, ondone }: { made: Made; title: string; ondone: () => void } = $props();

  // The tool follows the program's name until the person picks another.
  let picked = $state<Tool | null>(null);
  const tool = $derived(picked ?? toolFor(made.name));
  const e = $derived(engineOf(made.engine));
  const from = $derived(made.public ? "from anywhere" : made.owner ? "from your devices in the cell's network" : "from devices in the cell's network");
  const way = $derived(
    made.outside?.port
      ? connection({ engine: made.engine, host: made.public && made.outside.public ? made.outside.public : made.outside.mesh || "cell.mesh.internal", port: made.outside.port, database: made.database, user: made.user, password: made.password }, tool)
      : null,
  );
</script>

<div class="ax-pic made" role="status">
  <div class="hd">
    <AppIcon title={e.name} mark={mark([e.logo])} size={32} />
    <span><b>{made.name} may now {made.write ? "read and change" : "read"} {title}'s data</b><small>Encrypted, {from}. The password shows only here: copy it now.</small></span>
  </div>
  {#if way}
    <span class="ax-chips">{#each TOOLS as [t, label] (t)}<button type="button" class:on={tool === t} aria-pressed={tool === t} onclick={() => (picked = t)}>{label}</button>{/each}</span>
    {#if way.fields}
      <dl>{#each way.fields as [k, v] (k)}<dt>{k}</dt><dd><Copy value={v} label={k} secret={v === made.password} /></dd>{/each}</dl>
    {:else if way.text}
      <div class="one"><Copy value={way.text} label="the connection" /></div>
      {#if tool === "cli"}<dl><dt>Password</dt><dd><Copy value={made.password} label="the password" secret /></dd></dl>{/if}
    {/if}
    <p class="ax-note">{way.note}</p>
  {:else}
    <dl><dt>Password</dt><dd><Copy value={made.password} label="the password" secret /></dd></dl>
    <p class="ax-note">The address and the ways to connect follow here in a moment.</p>
  {/if}
  <div class="ax-acts"><button class="b" onclick={ondone}>Done</button></div>
</div>

<style>
  .made {
    display: grid;
    gap: 12px;
    margin: var(--s3) 0;
    box-shadow: inset 0 0 0 1.5px var(--accent-soft);
  }
  .hd {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: 12px;
    align-items: center;
  }
  .hd b {
    display: block;
    font-size: var(--t-sm);
  }
  .hd small {
    display: block;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  dl {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: 6px 12px;
    align-items: center;
    margin: 0;
    font-size: var(--t-cap);
  }
  dt {
    color: var(--mute);
  }
  dd {
    margin: 0;
    min-width: 0;
  }
  .one {
    min-width: 0;
  }
  .ax-note {
    margin: 0;
  }
</style>
