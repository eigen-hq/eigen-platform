<script lang="ts">
  import { read } from "$lib/api/read.svelte";
  import type { components } from "$lib/api/schema";
  import { backedUp, make, send } from "$lib/api/write";
  import { admin } from "$lib/rights";
  import { appTitle, type App } from "$lib/say";
  import { holds, when } from "$lib/words";
  import type { Standing } from "../parts/Stand.svelte";
  import { router } from "../shell/router.svelte";
  import BackupIcon from "phosphor-svelte/lib/ClockCounterClockwiseIcon";
  import MailIcon from "phosphor-svelte/lib/EnvelopeSimpleIcon";
  import OfMail from "./backups/OfMail.svelte";
  import OfApp from "./app/Backups.svelte";
  import Logo from "../parts/Logo.svelte";
  import Page from "../parts/Page.svelte";
  import Panel from "../parts/Panel.svelte";
  import Rows from "../parts/Rows.svelte";
  import ToApp from "../parts/ToApp.svelte";
  import Tool from "../parts/Tool.svelte";
  import Stand from "../parts/Stand.svelte";

  type S = components["schemas"];
  type Row = { a?: App; mail?: S["MailBackup"]; app: string; title: string; done: S["Backup"][]; gap?: S["BackupGap"] };
  const backups = read("/v0/backups"), gaps = read("/v0/backup-gaps"), apps = read("/v0/apps"), me = read("/v0/whoami");
  // There only where the platform has a mail server of its own.
  const mail = read("/v0/mail/backup");
  let find = $state("");
  const rows = $derived.by(() => {
    const by = new Map<string, S["Backup"][]>();
    for (const b of backups.value ?? []) if (b.phase === "Completed") by.set(b.app, [...(by.get(b.app) ?? []), b]);
    const m = mail.value;
    const ofMail: Row[] = m ? [{ mail: m, app: "mailboxes", title: "All mailboxes", done: [] }] : [];
    return (apps.value ?? [])
      .map((a): Row => ({ a, app: a.name, title: appTitle(apps.value, a.name), done: (by.get(a.name) ?? []).sort((x, y) => y.createdAt.localeCompare(x.createdAt)), gap: gaps.value?.find((g) => g.app === a.name) }))
      .concat(ofMail)
      .sort((a, b) => a.title.localeCompare(b.title));
  });
  const says: Record<S["BackupGap"]["state"], Standing> = {
    new: { say: "First one comes soon" },
    none: { say: "No backup", tone: "bad" },
    failed: { say: "Last one failed", tone: "bad" },
    late: { say: "Late", tone: "look" },
    incomplete: { say: "Not everything in it", tone: "look" },
  };
  /** An error beside a backup that came through is about cleaning up alone. */
  const late = (m: S["MailBackup"]) => !!m.error && m.at !== m.tried;
  const stands = (r: Row): Standing => (r.mail ? (late(r.mail) ? { say: "Last one failed", tone: "bad" } : { say: r.mail.copies.length ? "Backed up" : "None yet" }) : r.gap ? says[r.gap.state] : r.done.length ? { say: "Backed up" } : { say: "None yet" });
  const everything = () => make(async () => backedUp((await send("post", "/v0/backups", { body: {} })).backups));
  const shown = $derived(rows.filter((r) => holds(find, r.title)));
  const parts = $derived([
    { title: "Needs a look", items: shown.filter((r) => stands(r).tone) },
    { title: "Backed up", items: shown.filter((r) => !stands(r).tone) },
  ]);
  const open = $derived(rows.find((r) => r.app === router.open));
</script>

{#snippet mark(r: Row)}{#if r.mail}<MailIcon class="size-5" />{:else}{@render logo(r)}{/if}{/snippet}
{#snippet logo(r: Row)}<Logo names={[r.app]} title={r.title} />{/snippet}
{#snippet stand(r: Row)}<Stand {...stands(r)} />{/snippet}

<Page of={[backups, gaps, apps]} bind:find findLabel="Search apps">
  {#snippet tools()}{#if admin(me.value)}<Tool label="Back up everything now" icon={BackupIcon} does={everything} />{/if}{/snippet}
  <Rows
    label="App"
    {parts}
    {mark}
    key={(r) => r.app}
    name={(r) => r.title}
    columns={[
      { label: "Newest", width: "w-28", from: "md", text: (r) => when(r.mail?.at ?? r.done[0]?.completedAt) },
      { label: "Kept", width: "w-14", from: "lg", end: true, text: (r) => String((r.mail?.copies ?? r.done).length) },
      { label: "State", width: "w-44", cell: stand },
    ]}
    empty="No app found"
  />
  {#snippet panel()}
    {#if open}
      <Panel title={open.title}>
        {#snippet mark()}{@render ofRow(open)}{/snippet}
        {#if open.a}<OfApp a={open.a} name={open.title} />{:else if open.mail}<OfMail m={open.mail} late={late(open.mail)} />{/if}
        {#snippet foot()}{#if open.mail}<Tool label="See the mailboxes" icon={MailIcon} href="/mail" />{:else}<ToApp apps={apps.value} app={open.app} />{/if}{/snippet}
      </Panel>
    {/if}
  {/snippet}
</Page>

{#snippet ofRow(r: Row)}{@render mark(r)}{/snippet}
