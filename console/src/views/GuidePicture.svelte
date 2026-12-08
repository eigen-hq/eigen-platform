<script lang="ts">
  // The pictures of the guide's concepts (E-427), drawn by the console with
  // its own tiles and lines, still: "cell", "change", "backup" and "roles".
  // Each page says the same in words for agents and assistants.
  import { api, must } from "../lib/api/client";
  import Icon from "../lib/ui/Icon.svelte";
  import type { IconName } from "../lib/ui/icons";
  import Tile from "../lib/ui/Tile.svelte";

  let { name, compact = false }: { name: string; compact?: boolean } = $props();
  const domain = location.hostname.replace(/^console\./, "");
  // How long this cell keeps its copies, for whoever may read it.
  let kept = $state<{ retentionDays: number; keepCopies: number } | null>(null);
  $effect(() => {
    if (name !== "backup") return;
    api.GET("/v0/backup-settings").then(must).then((k) => (kept = k), () => (kept = null)); // not theirs to read: the words stay general
  });

  const roles = ["Admin", "Manager", "Auditor", "Viewer", "No role"];
  const can: { what: string; who: number[] }[] = [
    { what: "Knowledge, the guide and their own assistant", who: [0, 1, 2, 3, 4] },
    { what: "Read apps, changes, backups and machines", who: [0, 1, 2, 3] },
    { what: "Decide on updates, restarts and restores of their departments' apps", who: [0, 1] },
    { what: "Read Organization and the audit log", who: [0, 2] },
    { what: "Change the cell: apps, people, settings", who: [0] },
  ];
</script>

{#snippet node(icon: IconName, title: string, sub: string, tone: "neutral" | "ok" = "neutral")}
  <div class="node">
    <Tile {icon} {tone} size={34} />
    <span><strong>{title}</strong><small>{sub}</small></span>
  </div>
{/snippet}

<figure class="pic {name}" class:compact>
  {#if name === "backup"}
    <div class="chain" role="img" aria-label="Your apps' data is copied on a schedule, locked with the cell's key and kept at a backup target outside the cell; you bring an earlier copy back when you need it.">
      {@render node("apps", "Your apps", "files, databases, buckets")}
      <span class="arrow"><em>on a schedule</em></span>
      {@render node("lock", "Locked", "with the cell's own key")}
      <span class="arrow"></span>
      {@render node("backups", "Backup target", "outside the cell")}
    </div>
    <div class="back" aria-hidden="true"><Icon name="restore" size={14} /><span>Bring back an earlier copy when you need it</span></div>
    <figcaption>{#if kept}In this cell every copy stays {kept.retentionDays} days, and the newest {kept.keepCopies} of each app stay however old they are.{:else}Copies stay as long as the cell's retention says, and each app's newest stay however old they are.{/if}</figcaption>
  {:else if name === "change"}
    <div class="chain" role="img" aria-label="A change is proposed, the cell backs up the app's data, makes the change and checks the app's health; when the check fails it puts the app back as it was.">
      {@render node("draft", "Proposed", "by an agent or a person")}
      <span class="arrow"></span>
      {@render node("disk", "Backup", "of its data, first")}
      <span class="arrow"></span>
      {@render node("wrench", "Change", "applied")}
      <span class="arrow"></span>
      {@render node("pulse", "Health check", "does it still work?")}
      <span class="arrow"></span>
      {@render node("check", "Done", "in the change log", "ok")}
    </div>
    <div class="back" aria-hidden="true"><Icon name="restore" size={14} /><span>Check failed: put back as it was, by itself</span></div>
    <div class="split">
      <div>
        <h4><Icon name="bolt" size={15} />Applies by itself</h4>
        <p>What can be undone: restarts, small updates, safe settings, installs from the catalog.</p>
      </div>
      <div>
        <h4><Icon name="user" size={15} />Waits for you</h4>
        <p>What an undo cannot bring back, reaches outside the cell, costs money or widens rights.</p>
      </div>
    </div>
  {:else if name === "cell"}
    <div class="cellmap" role="img" aria-label="You run the cell from the console. Inside the cell: people, apps, agents and backups, on your machines. Backups go to a target outside the cell.">
      <div class="side">{@render node("desktop", "You", "in the console")}</div>
      <span class="arrow"></span>
      <div class="box">
        <p class="name"><span class="dot" aria-hidden="true"></span>Your cell<small>{domain}</small></p>
        <div class="grid">
          {@render node("users", "People", "one account each")}
          {@render node("apps", "Apps", "your company's software")}
          {@render node("agents", "Agents", "keep it running")}
          {@render node("backups", "Backups", "every app with data")}
        </div>
        <p class="ground"><Icon name="server" size={14} />Runs on your machines</p>
      </div>
      <span class="arrow"></span>
      <div class="side">{@render node("globe", "Backup target", "outside the cell")}</div>
    </div>
  {:else if name === "roles"}
    <div class="matrix" role="table" aria-label="Who may do what">
      <div class="mrow head" role="row">
        <span role="columnheader"></span>
        {#each roles as r (r)}<span role="columnheader">{r}</span>{/each}
      </div>
      {#each can as c (c.what)}
        <div class="mrow" role="row">
          <span role="rowheader">{c.what}</span>
          {#each roles as r, i (r)}
            <span role="cell" aria-label="{r}: {c.who.includes(i) ? 'yes' : 'no'}">{#if c.who.includes(i)}<i class="yes"><Icon name="check" size={12} stroke={2.6} /></i>{:else}<i class="no"></i>{/if}</span>
          {/each}
        </div>
      {/each}
    </div>
  {/if}
</figure>

<style>
  .pic {
    margin: 0;
    padding: 22px;
    border-radius: var(--radius-panel);
    background: var(--color-surface);
    box-shadow: 0 0 0 1px var(--color-line);
    display: flex;
    flex-direction: column;
    gap: 16px;
    overflow-x: auto;
  }
  .compact {
    padding: 16px;
  }
  .node {
    display: flex;
    align-items: center;
    gap: 10px;
    min-width: 0;
  }
  .node span {
    display: flex;
    flex-direction: column;
    min-width: 0;
    line-height: 1.3;
  }
  .node strong {
    font-size: 13.5px;
    color: var(--color-ink);
  }
  .node small {
    font-size: 12px;
    color: var(--color-muted);
  }
  .chain {
    display: flex;
    align-items: center;
    gap: 10px;
  }
  .chain .node {
    flex: 0 1 auto;
  }
  .change .chain .node {
    flex-direction: column;
    text-align: center;
    flex: 1 1 0;
  }
  /* A line with a head, and a word on it. */
  .arrow {
    position: relative;
    flex: 1 0 28px;
    height: 1px;
    background: var(--color-line-strong);
  }
  .change .arrow {
    flex: 0 0 22px;
    margin-bottom: 30px;
  }
  .arrow::after {
    content: "";
    position: absolute;
    right: -1px;
    top: -3px;
    border: 3.5px solid transparent;
    border-left: 5px solid var(--color-line-strong);
    border-right: 0;
  }
  .arrow em {
    position: absolute;
    left: 50%;
    bottom: 5px;
    transform: translateX(-50%);
    font-style: normal;
    font-size: 11.5px;
    white-space: nowrap;
    color: var(--color-muted);
  }
  .back {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 7px 12px;
    border-radius: 999px;
    border: 1px dashed var(--color-line-strong);
    align-self: center;
    font-size: 12.5px;
    color: var(--color-text);
  }
  .back :global(svg) {
    color: var(--color-muted);
  }
  figcaption {
    font-size: 12.5px;
    color: var(--color-muted);
    text-align: center;
  }
  .split {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 10px;
  }
  .split div {
    padding: 12px 14px;
    border-radius: var(--radius-box);
    background: var(--color-surface-2);
  }
  h4 {
    display: flex;
    align-items: center;
    gap: 7px;
    margin: 0 0 4px;
    font-size: 13px;
    color: var(--color-ink);
  }
  h4 :global(svg) {
    color: var(--color-muted);
  }
  .split p {
    margin: 0;
    font-size: 12.5px;
    line-height: 1.5;
    color: var(--color-text);
  }

  /* The cell: a box with what is inside, you on one side, the copies on the other. */
  .cellmap {
    display: flex;
    align-items: center;
    gap: 10px;
  }
  .cellmap .side {
    flex: none;
  }
  .cellmap .arrow {
    flex: 0 1 36px;
  }
  .box {
    flex: 1 1 auto;
    display: flex;
    flex-direction: column;
    gap: 14px;
    padding: 14px 16px;
    border-radius: var(--radius-hero);
    box-shadow: inset 0 0 0 1.5px var(--color-line-strong);
  }
  .name {
    display: flex;
    align-items: baseline;
    gap: 8px;
    margin: 0;
    font-weight: 650;
    color: var(--color-ink);
  }
  .name small {
    font-weight: 400;
    font-size: 12px;
    color: var(--color-muted);
  }
  .dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--color-ok);
    align-self: center;
  }
  .grid {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 12px 18px;
  }
  .ground {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 0;
    padding-top: 10px;
    border-top: 1px dashed var(--color-line-strong);
    font-size: 12.5px;
    color: var(--color-muted);
  }

  /* Roles: what each may do, as ticks. */
  .matrix {
    display: flex;
    flex-direction: column;
    min-width: 420px;
  }
  .mrow {
    display: grid;
    grid-template-columns: minmax(150px, 1fr) repeat(5, 62px);
    align-items: center;
    gap: 6px;
    padding: 8px 0;
    font-size: 13px;
  }
  .mrow + .mrow {
    border-top: 1px solid var(--color-hairline);
  }
  .head {
    font-size: 12px;
    font-weight: 600;
    color: var(--color-ink);
    text-align: center;
  }
  .mrow span[role="cell"] {
    display: grid;
    place-items: center;
  }
  .mrow span[role="rowheader"] {
    color: var(--color-text);
    line-height: 1.4;
  }
  .yes {
    display: grid;
    place-items: center;
    width: 20px;
    height: 20px;
    border-radius: 50%;
    background: var(--color-ok-tile);
    color: var(--color-ok);
  }
  .no {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--color-line);
  }

  @media (max-width: 720px) {
    .chain,
    .cellmap {
      flex-direction: column;
      align-items: stretch;
    }
    .change .chain .node {
      flex-direction: row;
      text-align: left;
    }
    .arrow,
    .change .arrow,
    .cellmap .arrow {
      flex: none;
      width: 1px;
      height: 18px;
      margin: 0 0 0 16px;
    }
    .arrow::after {
      right: auto;
      top: auto;
      bottom: -1px;
      left: -3px;
      border: 3.5px solid transparent;
      border-top: 5px solid var(--color-line-strong);
      border-bottom: 0;
    }
    .arrow em {
      left: 14px;
      bottom: auto;
      top: 2px;
      transform: none;
    }
    .split {
      grid-template-columns: 1fr;
    }
    /* On a phone the roles stand upright above their columns. */
    .matrix {
      min-width: 0;
    }
    .mrow {
      grid-template-columns: minmax(0, 1fr) repeat(5, 30px);
      gap: 4px;
      font-size: 12.5px;
    }
    .head span[role="columnheader"] {
      writing-mode: vertical-rl;
      transform: rotate(180deg);
      justify-self: center;
      font-size: 11.5px;
    }
  }
</style>
