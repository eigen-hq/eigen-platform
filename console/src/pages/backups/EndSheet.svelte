<script lang="ts">
  // Ending the whole cell (E-1430). One question, what should stay, with the
  // way back recommended: then what comes of the choice in the cell's own
  // names, and the address typed so that the right cell ends. This console
  // goes away with the cell, so what brings it back stands here before.
  import { onMount } from "svelte";
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { KEEP } from "../../lib/backup";
  import { takeSheet } from "../../lib/emergency";
  import { machineName, plural } from "../../lib/text";
  import { personName } from "../../lib/who";
  import CopyValue from "../../lib/ui/CopyValue.svelte";
  import Failure from "../../lib/ui/Failure.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import Kinds from "../../ds/page/Kinds.svelte";

  type S = components["schemas"];
  type Stays = "data" | "backups" | "nothing";
  let { stays = "data", sheet, onmove }: { stays?: Stays; /** The emergency sheet, while the company needs one. */ sheet?: S["BackupTarget"]["sheet"]; onmove: () => void } = $props();

  let v = $state<S["EndPlan"] | null>(null);
  let failed = $state<unknown>(null);
  async function load() {
    try {
      v = must(await api.GET("/v0/end"));
      failed = null;
    } catch (e) {
      // While the cell ends, no answer is what one expects.
      if (!v?.ordered) failed = e;
    }
  }
  onMount(() => {
    load();
    const t = setInterval(load, 5000);
    return () => clearInterval(t);
  });

  // svelte-ignore state_referenced_locally
  let picked = $state<Stays>(stays);
  let typed = $state("");
  let busy = $state(false);
  let saved = $state(false);
  let tried = $state<{ error: unknown; doing: string; again: () => void } | null>(null);
  async function act(doing: string, run: () => Promise<void>) {
    busy = true;
    tried = null;
    try {
      await run();
    } catch (error) {
      tried = { error, doing, again: () => act(doing, run) };
    } finally {
      busy = false;
    }
  }
  const end = () => act("ending the cell", async () => void (v = must(await api.POST("/v0/end", { body: { stays: picked, domain: typed.trim() } }))));
  const getSheet = () => act("making the emergency sheet", async () => (await takeSheet(), void (saved = true)));

  const options = $derived([
    { v: "data" as Stays, title: "Everything stays on the server", note: "Recommended. The cell only stops, and one command brings it back, months later too.", icon: "undo" as IconName },
    ...(v?.backups ? [{ v: "backups" as Stays, title: "Only the backups stay", note: "The server is emptied. The backups bring the cell back on any server.", icon: "backup" as IconName }] : []),
    { v: "nothing" as Stays, title: "Nothing stays", note: v?.backups ? "The backups and exports go too. Nobody can bring anything back." : "There are no backups. Nobody can bring anything back.", icon: "out" as IconName },
  ]);
  const where = $derived(v?.machines.toSorted().map(machineName).join(", ") ?? "");
  const same = $derived(!!v && typed.trim().toLowerCase() === v.domain.toLowerCase());
</script>

{#snippet back()}
  <p class="sh-p">To bring it back, sign in to {machineName(v!.machines.at(-1) ?? "")} as root and run this. It takes the newest release, brings your data up to it, and everyone signs in as before.</p>
  <div class="cmd"><CopyValue value={v!.command} box label="the command that brings the cell back" /></div>
{/snippet}

{#if failed}<Failure error={failed} doing="reading what ends with the cell" onretry={load} />{/if}

{#if v?.plan}
  <p class="sh-p">{v.plan.name} runs this cell for you. It ends with your plan there, and they delete its servers and what is on them.</p>
  <div class="acts"><a class="b p" href={v.plan.url} target="_blank" rel="noreferrer">Open {v.plan.name} <Icon name="out" size={13} /></a></div>
{:else if v?.ordered}
  <Notice kind="wait">{personName(v.ordered.by)} ended the cell. Within a few minutes sign-in, every app and this page go away.{#if v.ordered.stays === "nothing"}{" "}The backups go first; large ones take longer.{/if}</Notice>
  {#if v.ordered.stays === "data"}{@render back()}
  {:else if v.ordered.stays === "backups"}<p class="sh-p">Your emergency sheet says how the backups bring the cell back on any server.</p>{/if}
{:else if v}
  {#if v.failed}<div class="why"><Failure error={`${v.failed.what} ${v.failed.todo}${v.failed.raw ? ` Details: ${v.failed.raw}` : ""}`} doing="ending the cell" /></div>{/if}

  <h3 class="sh-h">What should stay?</h3>
  <Kinds bind:value={picked} {options} label="What should stay" />

  <div class="then">
    <p><Icon name="team" size={14} />Sign-in, every app, mail and this page end for everyone within a few minutes.</p>
    {#if picked === "data"}
      <p><Icon name="server" size={14} />All data stays on {where}. Keep the server: the data is lost with it. No new backups are made meanwhile.</p>
    {:else}
      <p><Icon name="server" size={14} />Everything of the cell goes from {where}. Rented servers go on costing money until you end the rent there.</p>
      {#if v.backups}<p><Icon name="backup" size={14} />{picked === "nothing" ? `The backups in ${v.backups} go${v.exports ? `, with ${plural(v.exports, "export")}` : ""}${v.places.length ? `, and the copies in ${v.places.join(", ")}` : ""}. If one of them cannot be deleted, the cell stays and I say why.` : `The backups stay in ${v.backups}${v.exports ? `, with ${plural(v.exports, "export")}` : ""}, and cost what that storage costs until you delete them.`}</p>{/if}
    {/if}
  </div>

  {#if picked === "data"}{@render back()}
  {:else if picked === "backups" && sheet}
    <p class="sh-p">{sheet.current ? "Only the emergency sheet opens the backups. You have the current one: make sure it lies outside the cell." : "Only the emergency sheet opens the backups, and nobody has the current one. Without it they are worth nothing."}</p>
    <div class="acts"><button class="b" class:p={!sheet.current && !saved} disabled={busy} onclick={getSheet}>{sheet.current || saved ? "Download it again" : "Download the sheet"}</button></div>
    {#if saved}<Notice>{KEEP}</Notice>{/if}
  {/if}

  <form class="frm" onsubmit={(e) => (e.preventDefault(), same && end())}>
    <label>To be sure it is this cell, type its address: {v.domain}<input bind:value={typed} autocapitalize="none" autocomplete="off" spellcheck="false" inputmode="url" /></label>
    <div class="acts">
      <button class="b" class:p={picked === "data"} class:warn={picked !== "data"} disabled={busy || !same}>{busy ? "One moment …" : picked === "data" ? "Stop the cell, keep the data" : picked === "backups" ? "Delete the cell, keep the backups" : "Delete everything for good"}</button>
      <button type="button" class="b" onclick={onmove}>Move to a new server instead</button>
    </div>
  </form>
  {#if tried}<div class="why"><Failure error={tried.error} doing={tried.doing} onretry={tried.again} /></div>{/if}
{/if}

<style>
  .then {
    display: grid;
    gap: 8px;
    margin: var(--s4) 0;
  }
  .then p {
    display: grid;
    grid-template-columns: 16px minmax(0, 1fr);
    gap: 8px;
    margin: 0;
    font-size: var(--t-sm);
    line-height: 1.45;
    text-wrap: pretty;
    overflow-wrap: anywhere;
  }
  .then :global(svg) {
    margin-top: 3px;
    color: var(--mute);
  }
  .acts {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .frm {
    margin-top: var(--s5);
  }
  .cmd {
    padding-bottom: 2px;
  }
  .why {
    margin: var(--s3) 0;
  }
</style>
