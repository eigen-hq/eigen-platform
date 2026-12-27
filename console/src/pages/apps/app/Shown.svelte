<script lang="ts">
  // What the one open sheet of the app page shows (Sheets.svelte).
  import { isUp } from "../../../lib/home";
  import { obj } from "../../../lib/change";
  import Access from "./Access.svelte";
  import ActsFor from "./ActsFor.svelte";
  import Addresses from "./Addresses.svelte";
  import Backups from "./Backups.svelte";
  import Calls from "./Calls.svelte";
  import ChangeIt from "./Change.svelte";
  import Inside from "./Container.svelte";
  import Holes from "../../security/Holes.svelte";
  import Database from "./Database.svelte";
  import DataCopy from "./DataCopy.svelte";
  import Devices from "./Devices.svelte";
  import Events from "./Events.svelte";
  import History from "./History.svelte";
  import Keys from "./Keys.svelte";
  import Knowledge from "./Knowledge.svelte";
  import Mail from "./Mail.svelte";
  import Models from "./Models.svelte";
  import Seen from "./Seen.svelte";
  import Notes from "./Notes.svelte";
  import Outside from "./Outside.svelte";
  import Picture from "./Picture.svelte";
  import Place from "./Placement.svelte";
  import Purpose from "./Purpose.svelte";
  import Reach from "./reach/Reach.svelte";
  import Repo from "./Repo.svelte";
  import Setup from "./Setup.svelte";
  import SignIn from "./SignIn.svelte";
  import Source from "./Source.svelte";
  import Store from "./Store.svelte";
  import Update from "./Update.svelte";
  import UsedFor from "./UsedFor.svelte";
  import Way from "./Way.svelte";
  import Wiring from "./Wiring.svelte";
  import type { AppPage } from "./page.svelte";

  type Container = { pod: NonNullable<AppPage["inspect"]>["pod"]; c: NonNullable<AppPage["inspect"]>["c"]; gone: boolean };
  let { s, inside, git }: { s: AppPage; /** The container it looks into. */ inside: Container | null; /** The app's own repository. */ git: string } = $props();
  const app = $derived(s.app!);
  const t = $derived(s.title);
</script>

{#if s.peek === "access"}<Access {s} />
{:else if s.peek === "address"}<Addresses {app} admin={s.admin} changes={s.changes} ask={s.patch} act={s.act} outcome={s.outcome} bind:asking={s.asking} copy={s.copy} copied={s.copied} wantsCalls={s.wantsCalls} block={s.block} hostOpens={s.hostOpens} />
{:else if s.peek === "devices"}<Devices {s} />
{:else if s.peek === "update"}<Update {s} />
{:else if s.peek === "repo"}<Repo {s} />
{:else if s.peek === "usedFor"}<UsedFor {s} />
{:else if s.peek === "keys"}<Keys {app} may={s.admin && !app.copyOf && (!app.owner || s.mine)} onsaved={s.reload.run} />
{:else if s.peek === "models"}<Models {app} admin={s.admin} me={s.me} changes={s.changes} act={s.act} outcome={s.outcome} bind:asking={s.asking} />{#if s.admin && !app.owner && !app.copyOf && s.talks}<Seen {s} />{/if}
{:else if s.peek === "acts"}<ActsFor {app} admin={s.admin} changes={s.changes} ask={s.patch} onuse={s.setAppTools} />
{:else if s.peek === "notes"}<Notes {s} />
{:else if s.peek === "picture"}<Picture {s} />
{:else if s.peek === "wiring"}<Wiring app={s.name} title={t} others={s.others} />
{:else if s.peek === "outside"}<Outside {app} admin={s.admin} nodes={s.nodes} changes={s.changes} act={s.act} outcome={s.outcome} bind:asking={s.asking} mine={s.mine} online={s.online} onlineAsked={s.onlineAsked} setOnline={s.setOnline} note={s.note} />
{:else if s.peek === "way"}<Way {s} />
{:else if s.peek === "door"}<Reach {s} />
{:else if s.peek === "purpose" && app.purpose}<Purpose app={s.name} title={t} purpose={app.purpose} onsaved={s.admin ? s.reload.run : undefined} />
{:else if s.peek === "knowledge"}<Knowledge {app} up={isUp(app)} changes={s.changes} task={s.note?.task} onswitch={s.setKnowledge} onleave={s.setLeftOut} onaccess={() => s.show("access")} onrestart={s.restart} ondiagnose={s.diagnose} />
{:else if s.peek === "placement"}<Place {app} nodes={s.nodes} admin={s.admin} asked={s.placementAsked} propose={s.setPlacement} />
{:else if s.peek === "store"}<Store {s} />
{:else if s.peek === "setup" && app.setup}<Setup found={app.setup} name={app.name} personal={!!app.owner} onsave={s.setup} />
{:else if s.peek === "datacopy"}<DataCopy {app} admin={s.admin} changes={s.changes} onchange={s.reload.run} />
{:else if s.peek === "database"}<Database app={s.name} title={t} engine={obj(s.needs.database).engine as string | undefined} />
{:else if s.peek === "signin"}<SignIn {s} />
{:else if s.peek === "events"}<Events events={s.events.slice(0, 30)} title={t} />
{:else if s.peek === "history"}<History app={s.name} title={t} />
{:else if s.peek === "backups"}<Backups {s} />
{:else if s.peek === "mail"}<Mail {s} />
{:else if s.peek === "calls"}<Calls {s} />
{:else if s.peek === "source" && git}<Source {s} url={git} />
{:else if s.peek === "holes"}<Holes app={s.name} title={t} check={app.vulnerabilities} takesUpdates={obj(app.spec).autoUpdate === true} admin={s.admin} onupdate={() => s.show("update")} />
{:else if s.peek === "change"}<ChangeIt {app} onnavigate={s.onnavigate} onclose={s.close} />
{:else if s.peek === "container" && inside}<Inside app={s.name} pod={inside.pod} container={inside.c} gone={inside.gone} events={s.events} />{/if}
