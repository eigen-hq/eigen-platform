<script lang="ts">
  // Everything one click deeper on the app page, one sheet at a time: a
  // card, a node of the picture or a tile names it, and it opens here.
  import { isUp } from "../../../lib/home";
  import { obj } from "../../../lib/change";
  import type { IconName } from "@cell/ui/icons";
  import Sheet from "../../../ds/Sheet.svelte";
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
  import type { AppPage, Peek } from "./page.svelte";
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

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
  const t = $derived(s.title);
  // A container keeps the last state of a pod that ended.
  const inside = $derived.by(() => {
    if (!s.inspect) return null;
    const p = s.pods?.find((x) => x.name === s.inspect!.pod.name);
    const c = p?.containers.find((x) => x.name === s.inspect!.c.name);
    return p && c ? { pod: p, c, gone: false } : { ...s.inspect, gone: true };
  });
  const git = $derived(app.adapted ? "" : s.source?.input.kind === "git" ? (s.source.input.url ?? "") : "");
  type Width = "" | "mid" | "wide";
  const heads = $derived<Partial<Record<Peek, [string, IconName, Width]>>>({
    access: [`Who can use ${t}`, "team", ""],
    address: [`Addresses of ${t}`, "globe", "wide"],
    devices: [`${t} on your devices`, "phone", "mid"],
    update: [`Version of ${t}`, "up", "mid"],
    usedFor: [`What ${t} is for`, "know", ""],
    keys: [`Keys of ${t}`, "key", ""],
    models: [`AI of ${t}`, "ai", "wide"],
    acts: [`${t} in people's name`, "robot", "wide"],
    wiring: [`What ${t} works with`, "map", "wide"],
    outside: [`What ${t} reaches outside`, "lan", ""],
    way: [`A place ${t} goes to`, "globe", "mid"],
    door: [`Who gets in to ${t}, and from where`, "lock", "wide"],
    purpose: [`What ${t} is for`, "know", "wide"],
    knowledge: [`${t} in Knowledge`, "know", "wide"],
    placement: [`Where ${t} runs`, "server", "wide"],
    store: [`Where ${t} keeps its data`, "server", "mid"],
    setup: [`Setup of ${t}`, "sliders", "wide"],
    datacopy: [`Data into ${t}`, "files", ""],
    database: [`Database of ${t}`, "db", ""],
    signin: [`Signing in to ${t}`, "login", "wide"],
    events: [`Events of ${t}`, "bell", "wide"],
    history: [`${t} over time`, "log", "wide"],
    backups: [`Backups of ${t}`, "backup", "mid"],
    mail: [`Mail of ${t}`, "mail", ""],
    calls: [`Calls of ${t}`, "phone", "wide"],
    source: [`Where ${t} comes from`, "files", "mid"],
    repo: [`${t} from its repository`, "log", "mid"],
    change: [`Change what ${t} can do`, "wrench", "wide"],
    notes: [`What I know about ${t}`, "book", "mid"],
    picture: [`What belongs to ${t}`, "map", "wide"],
    holes: [`Known holes in ${t}`, "bug", "mid"],
    container: [inside ? (inside.c.name === s.name ? `Inside ${t}` : `${inside.c.name} of ${t}`) : t, "server", "wide"],
  });
  const head = $derived(s.peek && heads[s.peek]);
</script>

{#if head}
  {#key s.peek}
    <Sheet title={head[0]} icon={head[1]} wide={head[2] === "wide"} mid={head[2] === "mid"} asks={s.peek !== "door"} onclose={s.close}>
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
    </Sheet>
  {/key}
{/if}
