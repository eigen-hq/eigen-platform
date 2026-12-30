<script lang="ts">
  // Ending the whole cell (E-1430), in two steps. First one question, what
  // should stay, with the way back recommended. Then what the person is about
  // to do, in the API's words, which an assistant says too: what goes, what
  // stays, what brings it back, and the address typed so that the right cell
  // ends. This console goes away with the cell, so all of it stands here before.
  import { backedUp } from "./backups";
  import { api, must } from "../../lib/api/client";
  import { upToDate } from "../../lib/visit.svelte";
  import type { components } from "../../lib/api/schema";
  import { KEEP } from "../../lib/backup";
  import { takeSheet } from "../../lib/emergency";
  import { saveExport } from "../../lib/save";
  import { bytes as big } from "../../lib/change";
  import { ago } from "../../lib/time";
  import { machineName } from "../../lib/text";
  import { personName } from "../../lib/who";
  import CopyValue from "../../lib/ui/CopyValue.svelte";
  import Failure from "../../lib/ui/Failure.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Kinds from "../../ds/page/Kinds.svelte";
  import { logoKeys, mark } from "../../lib/logos";

  type S = components["schemas"];
  type Stays = "data" | "backups" | "nothing";
  let { apps = [], stays = "data", onmove }: { apps?: S["App"][]; stays?: Stays; onmove: () => void } = $props();

  let v = $state<S["EndPlan"] | null>(null);
  let failed = $state<unknown>(null);
  async function load() {
    try {
      v = must(await api.GET("/v0/end"));
      // Without a place for backups there are none to keep.
      if (!v.ways.some((w) => w.stays === picked)) {
        picked = "data";
        sure = false;
      }
      failed = null;
    } catch (e) {
      // While the cell ends, no answer is what one expects.
      if (!v?.ordered) failed = e;
    }
  }
  upToDate(load, { every: 5000 });

  // svelte-ignore state_referenced_locally
  let picked = $state<Stays>(stays);
  /** The choice is made, and what comes of it stands there. */
  let sure = $state(false);
  let typed = $state("");
  let busy = $state(false);
  /** What the person just saved, and what they read about it. */
  let saved = $state<Record<string, string>>({});
  /** They end the cell without what it asks to save first. */
  let without = $state(false);
  /** The export they started to download has arrived. */
  let got = $state(true);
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
  const end = () => act("ending the cell", async () => void (v = must(await api.POST("/v0/end", { body: { stays: picked, domain: typed.trim(), ...(missing && without ? { withoutSheet: true } : {}) } }))));
  const getSheet = () => act("creating the emergency sheet", async () => (await takeSheet(), (saved.sheet = KEEP), await load()));
  const getExport = (folder: string) => act("downloading the export", async () => (await saveExport(folder), void (saved.export = "Wait until your browser has all of it. Deleting ends the download.", got = false)));
  const makeExport = () => act("starting the export", async () => (must(await api.POST("/v0/exports", { body: {} })), await load()));

  const options = $derived([
    { v: "data" as Stays, title: "All data", note: "Recommended. The cell only stops, and comes back whenever you like.", icon: "undo" as IconName },
    ...(v?.backups ? [{ v: "backups" as Stays, title: "Only the backups", note: "The servers are emptied. The backups can restore the cell.", icon: "backup" as IconName }] : []),
    { v: "nothing" as Stays, title: "Nothing", note: "Everything is deleted. It cannot be restored.", icon: "x" as IconName },
  ]);
  const signs: Record<S["EndPart"]["about"], IconName> = { apps: "apps", people: "team", mail: "mail", data: "server", since: "clock", backups: "backup", exports: "files", copies: "copy", rent: "card" };
  const shown = $derived(apps.filter(backedUp).map((a) => ({ title: a.title || a.name, mark: mark(logoKeys(a)) })));
  const way = $derived(v?.ways.find((w) => w.stays === picked));
  const missing = $derived(!!way?.save.some((x) => x.needed && !x.ready));
  const same = $derived(!!v && typed.trim().toLowerCase() === v.domain.toLowerCase());
</script>

{#snippet back()}
  <p class="sh-p">To restore it, sign in to {machineName(v!.machines.at(-1) ?? "")} as root and run this. Everyone then signs in as before.</p>
  <div class="cmd"><CopyValue value={v!.command} box label="the command that restores the cell" /></div>
{/snippet}

{#if failed}<Failure error={failed} doing="loading what ends with the cell" onretry={load} />{/if}

{#if v?.plan}
  <p class="sh-p">{v.plan.name} runs this cell for you. It ends with your plan there, and they delete its servers and what is on them.</p>
  <div class="acts"><a class="b p" href={v.plan.url} target="_blank" rel="noreferrer">Open {v.plan.name} <Icon name="out" size={13} /></a></div>
{:else if v?.ordered}
  <Notice kind="wait">{personName(v.ordered.by)} ended the cell. Within a few minutes sign-in, every app and this page go away.{#if v.ordered.stays === "nothing"}{" "}The backups go first; large ones take longer.{/if}</Notice>
  {#if v.ordered.stays === "data"}{@render back()}
  {:else if v.ordered.stays === "backups"}<p class="sh-p">Your emergency sheet says how the backups restore the cell on any server.</p>{/if}
{:else if v}
  {#if v.failed}<div class="why"><Failure error={`${v.failed.what} ${v.failed.todo}${v.failed.raw ? ` Details: ${v.failed.raw}` : ""}`} doing="ending the cell" /></div>{/if}

  {#if !sure || !way}
    <h3 class="ask">What should stay?</h3>
    <Kinds bind:value={picked} {options} label="What should stay" />
    <div class="acts go">
      <button class="b p" onclick={() => ((sure = true), (typed = ""), (tried = null), (without = false), (got = true))}>Continue</button>
      <button class="b" onclick={onmove}>Move to a new server instead</button>
    </div>
  {:else}
    <h3 class="ask" tabindex="-1" {@attach (h) => h.focus()}>{way.says}</h3>
    <div class="both">
      <section class="part" class:lost={way.final}>
        <h4>{way.final ? "Gone for good" : "Stops for everyone"}</h4>
        {#if shown.length}<span class="logos">{#each shown.slice(0, 8) as a}<AppIcon title={a.title} mark={a.mark} size={24} />{/each}{#if shown.length > 8}<em>+{shown.length - 8}</em>{/if}</span>{/if}
        <ul>{#each way.goes as g}<li><Icon name={signs[g.about]} size={15} />{g.says}</li>{/each}</ul>
      </section>
      <section class="part">
        <h4>Stays</h4>
        <ul>{#each way.remains as r}<li><Icon name={signs[r.about]} size={15} />{r.says}</li>{/each}</ul>
      </section>
    </div>
    <p class="back" class:never={picked === "nothing"}><Icon name={picked === "nothing" ? "warn" : "undo"} size={16} />{way.back}</p>
    {#if picked === "data"}<div class="cmd"><CopyValue value={v.command} box label="the command that restores the cell" /></div>{/if}

    {#if way.save.length}
      <section class="save" aria-label="Save first">
        <h4>Save first</h4>
        {#each way.save as x (x.kind)}
          <div class="one">
            <span class="ic" class:got={x.ready && x.kind === "sheet"}><Icon name={x.kind === "sheet" ? "key" : "files"} size={17} /></span>
            <p>{x.says}<small>{x.running ? "Being written now. Large ones take hours." : x.at ? `${x.ready ? "Made" : "Out of date, made"} ${ago(x.at)}${x.bytes ? `, ${big(x.bytes)}` : ""}` : "Not made yet"}</small></p>
            <div class="acts">
              {#if x.kind === "sheet"}<button class="b" class:p={!x.ready} disabled={busy} onclick={getSheet}>{x.ready ? "Download again" : "Download"}</button>
              {:else}
                {#if x.folder}<button class="b" class:p={x.ready} disabled={busy} onclick={() => getExport(x.folder!)}>Download</button>{/if}
                <button class="b" class:p={!x.folder} disabled={busy || x.running} onclick={makeExport}>{x.running ? "Exporting …" : x.folder ? "Make a new one" : "Export everything"}</button>
              {/if}
            </div>
          </div>
          {#if saved[x.kind]}<Notice>{saved[x.kind]}</Notice>{/if}
        {/each}
      </section>
    {/if}

    <form class="frm" onsubmit={(e) => (e.preventDefault(), same && (!missing || without) && got && end())}>
      <label>To be sure it is this cell, type its address: {v.domain}<input bind:value={typed} autocapitalize="none" autocomplete="off" spellcheck="false" inputmode="url" /></label>
      {#if saved.export && picked === "nothing"}<label class="wo"><input type="checkbox" bind:checked={got} />The download is finished.</label>{/if}
      {#if missing}<label class="wo"><input type="checkbox" bind:checked={without} />Without the sheet. Nobody can open the backups then.</label>{/if}
      <div class="acts">
        <button class="b" class:p={!way.final} class:del={way.final} disabled={busy || !same || (missing && !without) || !got}>{busy ? "One moment …" : picked === "data" ? "Stop the cell" : picked === "backups" ? "Delete it, keep the backups" : "Delete everything for good"}</button>
        <button type="button" class="b" onclick={() => (sure = false)}>Back</button>
      </div>
    </form>
    {#if tried}<div class="why"><Failure error={tried.error} doing={tried.doing} onretry={tried.again} /></div>{/if}
  {/if}
{/if}

<style>
  .ask {
    margin: 0 0 var(--s4);
    font-size: var(--t-lead);
    font-weight: 600;
    letter-spacing: var(--tr-s);
    text-wrap: balance;
    outline: none;
  }
  .both {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 260px), 1fr));
    gap: 8px;
  }
  .part {
    display: grid;
    align-content: start;
    gap: 12px;
    min-width: 0;
    padding: var(--s4);
    border-radius: var(--r-lg);
    background: var(--bg-page);
  }
  .part h4 {
    margin: 0;
    font-size: var(--t-sm);
    font-weight: 600;
    color: var(--mute);
  }
  .lost {
    background: color-mix(in srgb, var(--bad) 9%, var(--bg-page));
  }
  .lost h4,
  .lost li :global(svg) {
    color: var(--bad);
  }
  .logos {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
  }
  .logos em {
    font-style: normal;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .part ul {
    display: grid;
    gap: 10px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .part li,
  .back {
    display: grid;
    grid-template-columns: 16px minmax(0, 1fr);
    gap: 10px;
    font-size: var(--t-sm);
    line-height: 1.4;
    text-wrap: pretty;
    overflow-wrap: anywhere;
  }
  .part li :global(svg),
  .back :global(svg) {
    margin-top: 2px;
    color: var(--mute);
  }
  .back {
    margin: var(--s4) 0;
  }
  .never {
    font-weight: 600;
  }
  .never :global(svg) {
    color: var(--bad);
  }
  .acts {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
  .go {
    margin-top: var(--s4);
  }
  .save {
    margin: var(--s4) 0;
    padding: var(--s4);
    border-radius: var(--r-lg);
    background: var(--bg-page);
  }
  .save h4 {
    margin: 0 0 12px;
    font-size: var(--t-sm);
    font-weight: 600;
    color: var(--mute);
  }
  .one {
    display: grid;
    grid-template-columns: 36px minmax(0, 1fr) auto;
    align-items: center;
    gap: 12px;
  }
  .one p {
    margin: 0;
    font-size: var(--t-sm);
    line-height: 1.4;
    text-wrap: pretty;
  }
  .one small {
    display: block;
    margin-top: 2px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .ic {
    display: grid;
    place-items: center;
    width: 36px;
    height: 36px;
    border-radius: var(--r-md);
    background: color-mix(in srgb, var(--accent) 12%, transparent);
    color: var(--accent);
  }
  .got {
    background: color-mix(in srgb, var(--ok) 14%, transparent);
    color: var(--ok);
  }
  .frm .wo {
    display: flex;
    align-items: center;
    gap: 10px;
    font-weight: 400;
  }
  .wo input {
    flex: none;
    width: auto;
    margin: 0;
  }
  @media (max-width: 520px) {
    .one {
      grid-template-columns: 36px minmax(0, 1fr);
    }
    .one .acts {
      grid-column: 2;
    }
  }
  .frm {
    margin-top: var(--s4);
  }
  .frm .del {
    background: var(--bad);
    color: #fff;
  }
  .cmd {
    padding-bottom: 2px;
  }
  .why {
    margin: var(--s3) 0;
  }
</style>
