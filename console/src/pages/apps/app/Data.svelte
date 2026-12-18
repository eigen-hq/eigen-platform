<script lang="ts">
  // An app's backups and data (E-578): the last nights, how full its room
  // is, how to get something back, and whether that was tried.
  import { quantity } from "../../../lib/text";
  import { ago, localTimes } from "../../../lib/time";
  import { word } from "../../../lib/soul";
  import Icon from "../../../ds/Icon.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import Section from "../../../ds/page/Section.svelte";
  import { nightsOf } from "../../backups/backups";
  import { doneAt, gib, type AppPage } from "./page.svelte";

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
  const kept = $derived(!app.owner && !app.copyOf);
  const nights = $derived(kept && s.backups ? nightsOf(s.backups) : []);
  const bad = $derived(nights.filter((n) => n.state !== "ok"));
  const busy = $derived(s.backups?.some((b) => b.phase === "Running" || b.phase === "Pending"));
  const when = (iso: string) => {
    const d = new Date(iso), clock = d.toLocaleTimeString("en-GB", { hour: "numeric", minute: "2-digit" });
    const back = Math.round((new Date().setHours(0, 0, 0, 0) - new Date(iso).setHours(0, 0, 0, 0)) / 864e5);
    return back === 0 ? `today at ${clock}` : back === 1 ? `yesterday at ${clock}` : `on ${d.toLocaleDateString("en-GB", { weekday: "long", day: "numeric", month: "long" })}`;
  };
  const statement = $derived(busy ? "I am backing it up right now" : !kept ? (app.copyOf ? "A copy keeps no backups" : "No backups of a personal app") : s.lastOk ? `Backed up ${when(doneAt(s.lastOk))}` : "Nothing backed up yet");
  const what = $derived([app.data ? `${quantity(app.data.size)} of room for its data` : "", s.needs.database ? "a database" : ""].filter(Boolean).join(" and "));
  const at = $derived(s.places?.length ? `, each night, in ${word(s.places.length + 1)} places` : ", each night");
  const caption = $derived(kept ? (what ? `${what[0]!.toUpperCase()}${what.slice(1)}${at}.` : `Its settings${at}.`) : app.copyOf ? "It came from a backup and goes when you no longer need it." : `${what ? `${what[0]!.toUpperCase()}${what.slice(1)}. ` : ""}Make it a company app, and I back it up each night.`);
  // What its files and its database take on the disks now, every copy
  // counted, of the room they may fill.
  const took = $derived(s.disk ? s.disk.files + s.disk.database : 0);
  const room = $derived(app.data ? gib(app.data.size) * 1024 ** 3 * (app.data.secondCopy === "On" ? 2 : 1) : 0);
  const part = (n: number) => `${Math.min(100, (n / Math.max(room, took)) * 100)}%`;
  const size = (n: number) => (n >= 1024 ** 3 ? `${(n / 1024 ** 3).toFixed(1)} GB` : `${Math.max(1, Math.round(n / 1024 ** 2))} MB`);
  function open(night = "") {
    s.night = night;
    s.show("backups");
  }
</script>

<Section icon="backup" title="Backup and data" {statement} {caption}>
  {#snippet link()}{#if kept}<button class="lk" onclick={() => open()}>Backups ›</button>{/if}{/snippet}
  {#if nights.length}
    <div class="n14" style:--n={Math.max(7, nights.length)}>
      {#each nights as n, i (n.at)}<button type="button" class={n.state} class:now={i === nights.length - 1} title={n.label} aria-label="{n.label}. See what was kept." style:--j={i} onclick={() => open(new Date(n.at).toDateString())}></button>{/each}
    </div>
    <p class="small">{nights.length === 1 ? "The first night" : `${nights.length} nights, the newest on the right`}.{bad.length ? ` ${bad.some((n) => n.state === "miss") ? "Red: no backup that night." : "Hollow: it failed first, then I caught it up."}` : ""}</p>
  {/if}
  {#if took && room}
    <div class="sh" role="img" aria-label="{size(took)} of {size(room)} taken"><i style:width={part(s.disk!.files)}></i>{#if s.disk!.database}<i class="db" style:width={part(s.disk!.database)}></i>{/if}</div>
    <p class="small after">{s.disk!.database ? `Files ${size(s.disk!.files)}, database ${size(s.disk!.database)}` : `${size(took)} of files`}, with room for {size(room)}{app.data!.secondCopy === "On" ? ", both copies counted" : ""}.</p>
  {/if}
  {#if s.backups?.length && kept}
    <Row icon="reset" title="Bring something back" note="All of it as it was one night, or a copy to look at first">{#snippet trail()}<button class="lk" onclick={() => open()}>Pick a night ›</button>{/snippet}</Row>
  {/if}
  {#if kept && app.restoreTest}
    <Row icon="shield" title="Tried for real" note="{app.restoreTest.passed ? 'Brought back and checked' : 'The copy did not come up'}, {ago(app.restoreTest.at)}">
      {#snippet trail()}{#if app.restoreTest!.passed}<span class="okm"><Icon name="check" size={14} />it worked</span>{:else}<a class="lk" href="/backups">See why ›</a>{/if}{/snippet}
    </Row>
  {/if}
  {#if kept && app.restoreTestHeld}<Row icon="shield" title="The next try waits" note={localTimes(app.restoreTestHeld.message)} />{/if}
  {#if app.data || s.nodes.length > 1 || s.mine}
    <Row icon="server" title="Where it lies" note="{s.machines.join(' and ') || (s.up ? 'On your own machines' : 'No machine yet')}{app.data ? (s.copyOn ? ', with a second copy' : ', one copy') : ''}{s.growAsked ? '; more room is on its way' : ''}">{#snippet trail()}<button class="lk" onclick={() => s.show("store")}>{s.admin && s.growable ? "Room and copies" : "Open"} ›</button>{/snippet}</Row>
  {/if}
</Section>

<style>
  .n14 {
    display: grid;
    grid-template-columns: repeat(var(--n), minmax(0, 1fr));
    gap: 4px;
    height: 34px;
    margin-top: 4px;
  }
  .n14 button {
    padding: 0;
    border-radius: var(--r-xs);
    background: var(--hl3);
    transform-origin: 50% 100%;
    animation: growy 0.5s calc(0.15s + var(--j) * 28ms) var(--ease) both;
    transition: background var(--d1) var(--ease);
  }
  .n14 button:hover {
    background: var(--mute);
  }
  .n14 .now {
    background: var(--ink);
  }
  .n14 .late {
    background: none;
    box-shadow: inset 0 0 0 1.5px var(--hl3);
  }
  .n14 .miss {
    background: none;
    box-shadow: inset 0 0 0 1.5px var(--bad);
  }
  .small {
    margin: 8px 0 4px;
  }
  .sh {
    height: 8px;
    margin-top: 16px;
    border-radius: var(--r-pill);
    background: var(--tint2);
    overflow: hidden;
    display: flex;
    gap: 2px;
  }
  .sh i {
    min-width: 3px;
    background: var(--ink);
    transform-origin: 0 50%;
    animation: growx 0.7s 0.3s var(--ease) both;
  }
  .sh .db {
    background: var(--mute);
  }
</style>
