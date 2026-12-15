<script lang="ts">
  // The pictures of the guide's concepts (E-427), drawn with the design's
  // tiles and lines, still: "cell", "change", "backup" and "roles". Each
  // page says the same in words for agents and assistants.
  import { api, must } from "../../lib/api/client";
  import type { IconName } from "../../ds/icons";
  import Icon from "../../ds/Icon.svelte";
  import Mascot from "../../ds/Mascot.svelte";

  let { name }: { name: string } = $props();
  const domain = location.hostname.replace(/^console\./, "");
  // How long this cell keeps its copies, for whoever may read it.
  let kept = $state<{ retentionDays: number; keepCopies: number } | null>(null);
  $effect(() => {
    if (name !== "backup") return;
    api.GET("/v0/backup-settings").then(must).then(
      (k) => (kept = k),
      () => (kept = null), // not theirs to read: the words stay general
    );
  });

  const roles = ["Admin", "Manager", "Auditor", "Viewer", "No role"];
  const can: { what: string; who: number[] }[] = [
    { what: "Knowledge, the guide and their own assistant", who: [0, 1, 2, 3, 4] },
    { what: "Read apps, changes, backups and machines", who: [0, 1, 2, 3] },
    { what: "Decide on updates, restarts and restores of their departments' apps", who: [0, 1] },
    { what: "Read the team, access and the audit log", who: [0, 2] },
    { what: "Change the cell: apps, people, settings", who: [0] },
  ];
</script>

{#snippet node(icon: IconName, title: string, sub: string, done = false)}
  <div class="node" class:done>
    <span class="mt neu"><Icon name={icon} /></span>
    <span class="nm">{title}<small>{sub}</small></span>
  </div>
{/snippet}

<figure class="pic {name}">
  {#if name === "backup"}
    <div class="chain" role="img" aria-label="Your apps' data is copied on a schedule, locked with the cell's key and kept at a backup target outside the cell; you bring an earlier copy back when you need it.">
      {@render node("apps", "Your apps", "files, databases, buckets")}
      <span class="arrow"><em>on a schedule</em></span>
      {@render node("lock", "Locked", "with the cell's own key")}
      <span class="arrow"></span>
      {@render node("backup", "Backup target", "outside the cell")}
    </div>
    <div class="back" aria-hidden="true"><Icon name="undo" size={14} /><span>Bring back an earlier copy when you need it</span></div>
    <figcaption>{#if kept}In this cell every copy stays {kept.retentionDays} days, and the newest {kept.keepCopies} of each app stay however old they are.{:else}Copies stay as long as the cell's retention says, and each app's newest stay however old they are.{/if}</figcaption>
  {:else if name === "change"}
    <div class="chain steps" role="img" aria-label="A change is proposed, the cell backs up the app's data, makes the change and checks the app's health; when the check fails it puts the app back as it was.">
      {@render node("todo", "Proposed", "by an agent or a person")}
      <span class="arrow"></span>
      {@render node("db", "Backup", "of its data, first")}
      <span class="arrow"></span>
      {@render node("wrench", "Change", "applied")}
      <span class="arrow"></span>
      {@render node("info", "Health check", "does it still work?")}
      <span class="arrow"></span>
      {@render node("check", "Done", "in the change log", true)}
    </div>
    <div class="back" aria-hidden="true"><Icon name="undo" size={14} /><span>Check failed: put back as it was, by itself</span></div>
    <div class="split">
      <div>
        <b><Icon name="spark" size={14} />Applies by itself</b>
        <p>What can be undone: restarts, small updates, safe settings, installs from the catalog.</p>
      </div>
      <div>
        <b><Icon name="user" size={14} />Waits for you</b>
        <p>What an undo cannot bring back, reaches outside the cell, costs money or widens rights.</p>
      </div>
    </div>
  {:else if name === "cell"}
    <div class="cellmap" role="img" aria-label="You run the cell from the console. Inside the cell: people, apps, agents and backups, on your machines. Backups go to a target outside the cell.">
      <div class="side">{@render node("desktop", "You", "in the console")}</div>
      <span class="arrow"></span>
      <div class="box">
        <p class="name"><span class="dot"></span>Your cell<small>{domain}</small></p>
        <div class="grid">
          {@render node("team", "People", "one account each")}
          {@render node("apps", "Apps", "your company's software")}
          <div class="node"><span class="mt neu ag"><Mascot mood="neutral" size={20} /></span><span class="nm">Agents<small>keep it running</small></span></div>
          {@render node("backup", "Backups", "every app with data")}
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
            <span role="cell" aria-label="{r}: {c.who.includes(i) ? 'yes' : 'no'}">{#if c.who.includes(i)}<i class="yes"><Icon name="check" size={11} /></i>{:else}<i class="no"></i>{/if}</span>
          {/each}
        </div>
      {/each}
    </div>
  {/if}
</figure>

<style>
  .pic {
    display: grid;
    gap: var(--s4);
    margin: 0;
    padding: var(--s5);
    border-radius: var(--r-md);
    background: var(--bg-page);
    overflow-x: auto;
  }
  .node {
    display: flex;
    align-items: center;
    gap: 10px;
    min-width: 0;
  }
  .mt {
    width: 32px;
    height: 32px;
    flex: none;
    border-radius: var(--r-sm);
  }
  .mt :global(svg) {
    width: 16px;
    height: 16px;
  }
  .mt.ag {
    background: var(--surface);
  }
  .done .mt {
    background: var(--ink);
    color: var(--bg-page);
  }
  .nm {
    display: grid;
    min-width: 0;
    font-size: var(--t-sm);
    font-weight: 600;
    line-height: 1.3;
    color: var(--ink);
  }
  .nm small {
    font-size: var(--t-cap);
    font-weight: 400;
    color: var(--mute);
  }
  .chain {
    display: flex;
    align-items: center;
    gap: 10px;
  }
  .steps .node {
    flex: 1 1 0;
    flex-direction: column;
    text-align: center;
  }
  /* A line with a head, and a word on it. */
  .arrow {
    position: relative;
    flex: 1 0 28px;
    height: 1.5px;
    background: var(--hl3);
  }
  .steps .arrow {
    flex: 0 0 22px;
    margin-bottom: 34px;
  }
  .arrow::after {
    content: "";
    position: absolute;
    right: -1px;
    top: -3px;
    border: 3.5px solid transparent;
    border-left: 5px solid var(--hl3);
    border-right: 0;
  }
  .arrow em {
    position: absolute;
    left: 50%;
    bottom: 6px;
    transform: translateX(-50%);
    font-style: normal;
    font-size: var(--t-micro);
    white-space: nowrap;
    color: var(--mute);
  }
  .back {
    justify-self: center;
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 6px 12px;
    border-radius: var(--r-pill);
    border: 1.5px dashed var(--hl3);
    font-size: var(--t-cap);
    color: var(--t2);
  }
  figcaption {
    font-size: var(--t-cap);
    color: var(--mute);
    text-align: center;
  }
  .split {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 8px;
  }
  .split div {
    padding: 12px 14px;
    border-radius: var(--r-md);
    background: var(--surface);
  }
  .split b {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: var(--t-sm);
    color: var(--ink);
  }
  .split p {
    margin: 4px 0 0;
    font-size: var(--t-cap);
    line-height: 1.45;
    color: var(--t2);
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
    display: grid;
    gap: 14px;
    padding: 14px 16px;
    border-radius: var(--r-lg);
    background: var(--surface);
  }
  .name {
    display: flex;
    align-items: baseline;
    gap: 8px;
    margin: 0;
    font-weight: 600;
    color: var(--ink);
  }
  .name small {
    font-weight: 400;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .dot {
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
    border-top: 1.5px dashed var(--hl3);
    font-size: var(--t-cap);
    color: var(--mute);
  }
  /* Roles: what each may do, as ticks. */
  .matrix {
    display: grid;
    min-width: 420px;
  }
  .mrow {
    display: grid;
    grid-template-columns: minmax(150px, 1fr) repeat(5, 62px);
    align-items: center;
    gap: 6px;
    padding: 8px 0;
    font-size: var(--t-cap);
  }
  .mrow + .mrow {
    border-top: 1px solid var(--hl);
  }
  .head {
    font-weight: 600;
    color: var(--ink);
    text-align: center;
  }
  .mrow span[role="cell"] {
    display: grid;
    place-items: center;
  }
  .mrow span[role="rowheader"] {
    color: var(--t2);
    line-height: 1.4;
  }
  .yes {
    display: grid;
    place-items: center;
    width: 20px;
    height: 20px;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
  }
  .no {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--hl3);
  }
  @media (max-width: 720px) {
    .chain,
    .cellmap {
      flex-direction: column;
      align-items: stretch;
    }
    .steps .node {
      flex-direction: row;
      text-align: left;
    }
    .arrow,
    .steps .arrow,
    .cellmap .arrow {
      flex: none;
      width: 1.5px;
      height: 18px;
      margin: 0 0 0 15px;
    }
    .arrow::after {
      right: auto;
      top: auto;
      bottom: -1px;
      left: -3px;
      border: 3.5px solid transparent;
      border-top: 5px solid var(--hl3);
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
    .matrix {
      min-width: 0;
    }
    .mrow {
      grid-template-columns: minmax(0, 1fr) repeat(5, 30px);
      gap: 4px;
    }
    .head span[role="columnheader"] {
      writing-mode: vertical-rl;
      transform: rotate(180deg);
      justify-self: center;
    }
  }
</style>
