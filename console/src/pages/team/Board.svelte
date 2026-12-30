<script lang="ts">
  // Who may open what, as the cell's wall with a door for everyone and one
  // for each group (E-577, E-1799): its people stand in front, the apps it
  // leads to behind it. Who comes from outside has a door of their own
  // (E-939), as have the people an app opens to one by one (E-1137). What
  // is closed stands behind a shut door, what asks nobody to sign in behind
  // an open one. Tap an app and the doors open or close for it; tap a face
  // and what that person opens stays lit.
  import { scale } from "svelte/transition";
  import { ownOf } from "../../lib/access";
  import { api, must } from "../../lib/api/client";
  import { waits } from "../../lib/decide";
  import { andList } from "../../lib/deploy";
  import { settle } from "../../lib/settle";
  import { logoKeys, mark } from "../../lib/logos";
  import { itemPath } from "../../lib/route";
  import { setAccess } from "../../lib/setaccess";
  import { appsOf, firstName, guestsOf, initials, isRoleGroup, nameOf, ordered, staffOf, companyApps, untilWords, type App, type Group, type User } from "../../lib/team";
  import { plural } from "../../lib/text";
  import Failure from "../../lib/ui/Failure.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import { moment } from "../../shell/moment.svelte";
  import { moves } from "../../ds/alive";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Doorway from "../../ds/viz/Doorway.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { phone } from "../../ds/phone.svelte";
  import Rooms, { type Room } from "./Rooms.svelte";
  import type { TeamData } from "./data";

  let { d, admin, start, ongroup, onnew, onchanged }: { d: TeamData; admin: boolean; /** An app to start with in hand. */ start?: string; ongroup: (name: string) => void; onnew: () => void; onchanged: () => Promise<void> } = $props();

  const people = $derived(staffOf(d.users));
  const guests = $derived(guestsOf(d.users).filter((u) => u.active));
  const groups = $derived(ordered(d.groups));
  const rooms = $derived(groups.filter((g) => g.kind !== "team" || !groups.some((p) => p.name === g.parent)));
  const teams = (g: Group) => groups.filter((t) => t.kind === "team" && t.parent === g.name);
  const apps = $derived(companyApps(d.apps));
  const exists = (g: string) => d.groups.some((x) => x.name === g);

  // What the person holds: an app whose doors they set, or someone to look at.
  type Hand = { app: string; picks: string[] } | { person: string } | null;
  // svelte-ignore state_referenced_locally
  let hand = $state<Hand>(start ? lift(start) : null);
  function lift(name: string): Hand {
    const a = companyApps(d.apps).find((x) => x.name === name);
    // A group that is gone lets nobody in: it drops out with the next change.
    return a ? { app: name, picks: a.groups.filter(exists) } : null;
  }
  const held = $derived(hand && "app" in hand ? apps.find((a) => a.name === (hand as { app: string }).app) : undefined);
  const seen = $derived(hand && "person" in hand ? [...people, ...guests].find((u) => u.username === (hand as { person: string }).person) : undefined);
  const opensOf = $derived(seen ? new Set(appsOf(seen, d.apps, d.groups).map((a) => a.name)) : null);
  const movable = $derived(!!held && admin && !held.open);

  let busy = $state(false);
  let failed = $state<unknown>(null);
  // What became of the last one saved: on its way until its change ended (E-910).
  let done = $state<{ app: string; at: "runs" | "waits" | "ended"; change: string; before?: string[] } | null>(null);
  let gone = false;
  $effect(() => () => void (gone = true));

  // An app stands where its doors are; the one in hand already where it would go.
  const doors = (a: App) => (hand && "app" in hand && hand.app === a.name ? hand.picks : a.groups);
  const shut = (a: App) => a.firstSignIn.pending || (doors(a).length > 0 && !doors(a).some((g) => !isRoleGroup(g) && d.groups.some((x) => x.name === g && (!x.app || x.members.length))));
  const hall = $derived(apps.filter((a) => !a.open && !a.firstSignIn.pending && !doors(a).length));
  const closed = $derived(apps.filter((a) => !a.open && shut(a)));
  const bare = $derived(apps.filter((a) => a.open && a.url));
  // Without an address nobody can come to it, only other apps.
  const walled = $derived(apps.filter((a) => a.open && !a.url));
  const inside = (g: Group) => apps.filter((a) => !a.open && !a.firstSignIn.pending && doors(a).includes(g.name));
  const members = (g: Group) => people.filter((u) => u.groups.includes(g.name));
  const aloneIn = (a: App) => { const own = ownOf({ name: a.name, groups: doors(a) }, d.groups); return own ? members(own) : []; };
  const single = $derived(apps.filter((a) => !a.open && !a.firstSignIn.pending && aloneIn(a).length));
  const theirs = $derived(apps.filter((a) => guests.some((u) => appsOf(u, [a], d.groups).length)));
  const alone = $derived([...new Set((held ? [held] : single).flatMap(aloneIn))]);
  const whyShut = (a: App) => (a.firstSignIn.pending ? "until set up" : a.groups.every(isRoleGroup) ? "admins only" : ownOf(a, d.groups) ? "nobody yet" : "its group is gone");
  const title = (a: App) => a.title || a.name;

  const toggle = (g: string) => {
    if (!hand || !("app" in hand)) return;
    done = null;
    // Who it opens to one by one stays beside the groups.
    const own = held && !hand.picks.length ? ownOf(held, d.groups)?.name : undefined;
    hand = { ...hand, picks: !g ? [] : hand.picks.includes(g) ? hand.picks.filter((x) => x !== g) : [...hand.picks, ...(own ? [own] : []), g] };
  };
  const pickApp = (a: App) => {
    failed = null;
    done = null;
    hand = hand && "app" in hand && hand.app === a.name ? null : lift(a.name);
  };
  const pickPerson = (u: User) => ((done = null), (failed = null), (hand = seen?.username === u.username ? null : { person: u.username }));
  const drop = () => ((hand = null), (failed = null), (done = null));

  // Who gets in and who no longer does, once this is saved.
  const same = $derived(!held || !hand || !("app" in hand) || ([...hand.picks].sort().join() === [...held.groups].sort().join()));
  const sway = $derived.by(() => {
    if (!held || !hand || !("app" in hand) || same) return { more: [] as User[], less: [] as User[] };
    const next = { ...held, groups: hand.picks };
    const may = (a: App, u: User) => appsOf(u, [a], d.groups).length > 0;
    return { more: people.filter((u) => may(next, u) && !may(held!, u)), less: people.filter((u) => !may(next, u) && may(held!, u)) };
  });
  const openNow = $derived(held ? [...people, ...guests].filter((u) => appsOf(u, [held!], d.groups).length) : []);
  const heldOpens = (u: User) => !!held && openNow.some((x) => x.username === u.username);

  async function save(to?: string[]) {
    if (!held || !hand || !("app" in hand)) return;
    const a = held;
    const before = to ? undefined : a.groups.filter(exists);
    const picks = to ?? hand.picks;
    hand = { app: a.name, picks };
    busy = true;
    failed = null;
    try {
      const c = (await setAccess(a.name, { groups: picks }))!;
      const mine = (done = { app: a.name, at: waits(c) ? "waits" : "runs", change: c.name, before });
      if (done.at === "waits") return void moment.show("ask");
      const e = await settle(async () => must(await api.GET("/v0/changes/{name}", { params: { path: { name: c.name } } })), () => gone || done?.change !== mine.change);
      await onchanged();
      // Whoever took up something else meanwhile keeps it in hand.
      if (!e || done?.change !== mine.change) return;
      // What did not work stays in hand, to try again or to change.
      hand = e.phase === "Succeeded" ? lift(a.name) : { app: a.name, picks };
      if (e.phase !== "Succeeded") {
        done = null;
        throw new Error(e.message || "It did not work");
      }
      done = { ...mine, at: "ended" };
      moment.show("happy");
    } catch (e) {
      failed = e;
      moment.show("sorry");
    } finally {
      busy = false;
    }
  }
  const pop = { duration: 240, start: 0.5 };
  const onkey = (e: KeyboardEvent) => e.key === "Escape" && hand && !busy && drop();
</script>

<svelte:window onkeydown={onkey} />



{#snippet face(u: User, small = false)}
  <button type="button" class="fa" class:small class:lit={seen?.username === u.username || (u.guest && heldOpens(u))} class:dim={(seen && seen.username !== u.username) || (u.guest && held && !heldOpens(u))} class:fresh={!u.lastLogin} title="{nameOf(u)}{u.guest ? `, ${untilWords(u)}` : ''}" aria-label="{nameOf(u)}: show what they open" aria-pressed={seen?.username === u.username} onclick={() => pickPerson(u)} data-i={initials(nameOf(u))}></button>
{/snippet}

{#snippet tile(a: App, note = "")}
  {@const mine = held?.name === a.name}
  <button type="button" class="ap" class:mine class:dim={(held && !mine) || (opensOf && !opensOf.has(a.name))} aria-pressed={mine} aria-label="{title(a)}{note ? ` ${note}` : ''}: {admin ? 'change who may open it' : 'who may open it'}" onclick={() => pickApp(a)} in:scale={moves() && mine ? pop : { duration: 0 }}>
    <AppIcon title={title(a)} mark={mark(logoKeys(a))} size={44} />
    <span>{title(a)}</span>{" "}
    {#if note}<small>{note}</small>{/if}
  </button>
{/snippet}

{#snippet door(key: string, name: string)}
  {#if movable && hand && "app" in hand}
    {@const on = key ? hand.picks.includes(key) : !hand.picks.length}
    <button type="button" class="hit" class:on aria-pressed={on} aria-label="{name}: {on ? 'may open it' : 'may not open it'}" disabled={busy} onclick={() => toggle(key)}><i><Icon name={on ? "check" : "plus"} size={16} /></i></button>
  {/if}
{/snippet}

{#snippet faces(us: User[], most = 5)}
  <span class="fs">{#each us.slice(0, most) as u (u.username)}{@render face(u)}{/each}{#if us.length > most}<em>+{us.length - most}</em>{/if}</span>
{/snippet}

{#snippet room(g: Group, sub = false)}
  {@const us = members(g)}
  {@const on = !!hand && "app" in hand && hand.picks.includes(g.name)}
  <div class="row" class:sub class:go={movable} class:on={movable && on} class:dim={seen && !seen.groups.includes(g.name) && !(seen.guest && inside(g).some((a) => opensOf!.has(a.name)))}>
    <div class="who"><button type="button" class="rn" onclick={() => ongroup(g.name)} aria-label="{g.title}: people and kind">{g.title}</button>{#if us.length}{@render faces(us)}{:else}<small>empty</small>{/if}</div>
    <Doorway icon="team" shut={movable && !on} />
    <div class="as">{#each inside(g) as a (a.name)}{@render tile(a)}{:else}<small>What everyone opens</small>{/each}</div>
    {@render door(g.name, g.title)}
  </div>
  {#if !sub}{#each teams(g) as t (t.name)}{@render room(t, true)}{/each}{/if}
{/snippet}

{#if phone.current}
  <Rooms
    onnew={admin ? onnew : undefined}
    rooms={[
      { key: "/all", name: "Everyone", icon: "team", people: people.length, apps: hall },
      ...groups.map((g): Room => ({ key: g.name, name: g.title, icon: "team", people: members(g).length, apps: inside(g), go: () => ongroup(g.name) })),
      ...(single.length ? [{ key: "/single", name: "Single people", icon: "user", people: alone.length, apps: single } as Room] : []),
      ...(guests.length ? [{ key: "/guests", name: "From outside", icon: "login", people: guests.length, apps: theirs } as Room] : []),
      ...(closed.length ? [{ key: "/closed", name: "Closed", icon: "lock", apps: closed, notes: Object.fromEntries(closed.map((a) => [a.name, whyShut(a)])) } as Room] : []),
      ...(bare.length ? [{ key: "/bare", name: "No sign-in", icon: "globe", apps: bare } as Room] : []),
      ...(walled.length ? [{ key: "/walled", name: "Only for other apps", icon: "lock", apps: walled } as Room] : []),
    ]}
  />
{:else}
<div class="board" role="group" aria-label="Who can use which app">
  <div class="cell">
    <div class="floor" aria-hidden="true"></div>
    <div class="row" class:go={movable} class:on={movable && hand && "app" in hand && !hand.picks.length}>
      <div class="who"><b class="rn">Everyone</b>{@render faces(people)}</div>
      <Doorway icon="home" shut={movable && !!hand && "app" in hand && hand.picks.length > 0} />
      {#if apps.length}<div class="as">{#each hall as a (a.name)}{@render tile(a)}{/each}</div>
      {:else if admin}<a class="b" href="/catalog"><Icon name="plus" size={14} />Find the first app</a>{/if}
      {@render door("", "Everyone")}
    </div>
    {#each rooms as g (g.name)}{@render room(g)}{/each}
    {#if admin}<div class="row new"><button type="button" class="b" onclick={onnew} disabled={movable}><Icon name="plus" size={14} />New group</button></div>{/if}
    {#if single.length || movable}
      <div class="row">
        <div class="who"><b class="rn">Single people</b>{@render faces(alone)}</div>
        <Doorway icon="user" shut={!alone.length} />
        <div class="as">
          {#if held && !held.open}<p>{alone.length ? `${andList(alone.map(firstName))} ${alone.length > 1 ? "open" : "opens"} ${title(held)} without a group.` : `Nobody opens ${title(held)} without a group.`}{#if admin}{" "}<a class="lk" href="{itemPath('/apps', held.name)}#access">Choose people ›</a>{/if}</p>
          {:else}{#each single as a (a.name)}{@render tile(a)}{/each}{/if}
        </div>
      </div>
    {/if}
    {#if guests.length}
      <div class="row">
        <div class="who"><b class="rn">From outside</b>{@render faces(guests)}</div>
        <Doorway icon="key" />
        <div class="as">
          {#if held && !held.open}<p>{guests.some(heldOpens) ? `${andList(guests.filter(heldOpens).map(firstName))} ${guests.filter(heldOpens).length > 1 ? "open" : "opens"} ${title(held)}, whatever you set for the groups.` : `Nobody from outside opens ${title(held)}.`}</p>
          {:else}{#each theirs as a (a.name)}{@render tile(a)}{/each}{/if}
        </div>
      </div>
    {/if}
    {#if bare.length}
      <div class="row wide">
        <div class="who"><b class="rn">No sign-in</b><small>Anyone with the link</small></div>
        <Doorway icon="globe" open />
        <div class="as">{#each bare as a (a.name)}{@render tile(a)}{/each}</div>
      </div>
    {/if}
    {#if closed.length}
      <div class="row">
        <div class="who"><b class="rn">Closed</b></div>
        <Doorway icon="lock" shut />
        <div class="as">{#each closed as a (a.name)}{@render tile(a, whyShut(a))}{/each}</div>
      </div>
    {/if}
    {#if walled.length}
      <div class="row">
        <div class="who"><b class="rn">No door</b><small>Only other apps get to it</small></div>
        <span></span>
        <div class="as">{#each walled as a (a.name)}{@render tile(a)}{/each}</div>
      </div>
    {/if}
  </div>

  {#if hand && (held || seen)}
    <div class="bar" role="status">
      {#if held}
        <AppIcon title={title(held)} mark={mark(logoKeys(held))} size={40} />
        <span class="bt">
          {#if failed}<Failure error={failed} doing="changing who may open it" onretry={() => save()} />
          {:else if done?.at === "runs"}<Notice kind="wait">I set the doors of {title(held)}. It takes a moment.</Notice>
          {:else if done?.at === "waits"}<b>Asked for. Someone must approve it.</b>
          {:else if done}<Notice>{plural(openNow.length, "person", "people")} may open {title(held)} now.</Notice>
          {:else if held.open}<b>{title(held)} lets in whoever has the address.</b>
          {:else if same}<b>{held.firstSignIn.pending ? "Only admins, until it is set up" : admin ? `Who may open ${title(held)}?` : `${plural(openNow.length, "person", "people")} may open ${title(held)}`}</b>
            <span class="fs">{#each openNow.slice(0, 8) as u (u.username)}<i class="fa" data-i={initials(nameOf(u))}></i>{/each}{#if openNow.length > 8}<em>+{openNow.length - 8}</em>{/if}</span>
          {:else}
            {#each [[sway.more, sway.more.length === 1 ? "more gets in" : "more get in", "plus"], [sway.less, sway.less.length === 1 ? "no longer gets in" : "no longer get in", "x"]] as const as [us, w, ic] (w)}
              {#if us.length}<span class="sw-l"><span class="fs">{#each us.slice(0, 5) as u (u.username)}<i class="fa" class:gone={ic === "x"} data-i={initials(nameOf(u))}></i>{/each}</span><b>{us.length} {w}</b></span>{/if}
            {/each}
            {#if !sway.more.length && !sway.less.length}<b>Nobody gains or loses it.</b>{/if}
          {/if}
        </span>
        <span class="ba">
          {#if done}
            <a class="b" href={itemPath("/changes", done.change)}>The change</a>
            {#if done.at === "ended" && done.before}<button class="b" disabled={busy} onclick={() => save(done?.before)}><Icon name="undo" size={14} />Undo</button>{/if}
          {:else if !same}<button class="b p" disabled={busy} onclick={() => save()}>{busy ? "Saving …" : sway.more.length && !sway.less.length ? "Give access" : sway.less.length && !sway.more.length ? "Take it away" : "Save"}</button>
          {:else}<a class="b" href={itemPath("/apps", held.name)}>Its page</a>{/if}
          <button class="b q" disabled={busy} onclick={drop} aria-label="Put it back"><Icon name="x" size={14} /></button>
        </span>
      {:else if seen}
        <span class="fa big" data-i={initials(nameOf(seen))}></span>
        <span class="bt"><b>{firstName(seen)} opens {plural(opensOf?.size ?? 0, "app")}</b></span>
        <span class="ba"><a class="b" href={itemPath("/team", seen.username)}>More on {firstName(seen)}</a><button class="b q" onclick={drop} aria-label="Show everything again"><Icon name="x" size={14} /></button></span>
      {/if}
    </div>
  {/if}
</div>
{/if}

<style>
  .board {
    display: grid;
    gap: var(--s3);
  }
  .cell {
    --name: 170px;
    --door: 46px;
    --edge: calc(var(--name) + 14px + var(--door) / 2);
    position: relative;
    display: grid;
    gap: 4px;
    margin-top: var(--s4);
    padding: 20px 0;
  }
  /* The floor behind the wall, as under Network. */
  .floor {
    position: absolute;
    inset: 0 0 0 var(--edge);
    border-radius: 24px;
    background:
      radial-gradient(120% 90% at 50% 0, color-mix(in oklch, var(--ink) 5%, transparent), transparent 70%),
      var(--bg-page);
    box-shadow:
      inset 0 1px 0 color-mix(in oklch, var(--ink) 10%, transparent),
      inset 0 0 0 1px var(--hl);
  }
  .row {
    position: relative;
    display: grid;
    grid-template-columns: var(--name) var(--door) minmax(0, 1fr);
    column-gap: 14px;
    align-items: start;
    min-height: 92px;
    padding: 6px 12px 6px 0;
    border-radius: var(--r-md);
    transition: opacity var(--d2) var(--ease);
  }
  .row > :global(.door) {
    margin-top: 2px;
  }
  .row.sub .who {
    padding-left: var(--s4);
  }
  .row.new {
    min-height: 0;
  }
  .row.new .b {
    justify-self: start;
    background: var(--quiet, var(--bg-page));
  }
  .row > .b {
    justify-self: start;
    align-self: center;
    text-decoration: none;
  }
  .who {
    display: grid;
    align-content: center;
    justify-items: start;
    gap: 8px;
    min-width: 0;
    min-height: 76px;
  }
  .row small {
    font-size: var(--t-cap);
    line-height: 1.35;
    color: var(--mute);
  }
  .as > small,
  .as > p {
    grid-column: 1 / -1;
    align-self: center;
    margin: 0;
    padding: 28px 8px 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  /* The light of the open door. */
  .row.wide::before {
    content: "";
    position: absolute;
    left: var(--edge);
    top: 0;
    bottom: 0;
    right: 1px;
    background: linear-gradient(90deg, color-mix(in oklch, var(--warn) 48%, transparent), color-mix(in oklch, var(--warn) 10%, transparent) 55%, transparent 92%);
    clip-path: polygon(0 16%, 100% 0, 100% 100%, 0 88%);
  }
  .rn {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    font-size: var(--t-body);
    font-weight: 600;
    letter-spacing: var(--tr-s);
    min-width: 0;
    overflow-wrap: anywhere;
  }
  button.rn {
    cursor: pointer;
  }
  button.rn:hover {
    color: var(--link);
  }
  .fs {
    display: inline-flex;
    align-items: center;
  }
  .fs em {
    margin-left: 6px;
    font-style: normal;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .fa {
    width: 30px;
    height: 30px;
    flex: none;
    border: 0;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: color-mix(in oklch, var(--ink) 12%, var(--bg-page));
    color: var(--ink);
    font: inherit;
    font-style: normal;
    font-size: var(--t-mark);
    font-weight: 600;
    box-shadow: 0 0 0 2px var(--surface);
    transition: opacity var(--d2) var(--ease), transform var(--d2) var(--ease);
  }
  button.fa {
    cursor: pointer;
  }
  button.fa:hover,
  button.fa:focus-visible {
    transform: translateY(-2px);
    box-shadow: 0 0 0 2px var(--ink);
    z-index: 1;
    outline: 0;
  }
  .fa + .fa {
    margin-left: -5px;
  }
  .fa.fresh {
    background: var(--bg-page);
    box-shadow: inset 0 0 0 1.5px var(--line), 0 0 0 2px var(--bg-page);
    color: var(--mute);
  }
  .fa.lit {
    background: var(--ink);
    color: var(--bg-page);
    z-index: 1;
  }
  .as {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(4.75rem, 1fr));
    gap: 4px 2px;
    min-width: 0;
  }
  .ap {
    display: grid;
    justify-items: center;
    align-content: start;
    gap: 6px;
    padding: 6px 2px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    color: inherit;
    font: inherit;
    cursor: pointer;
    min-width: 0;
    transition: opacity var(--d2) var(--ease), background var(--d1) var(--ease);
  }
  .ap:hover,
  .ap:focus-visible {
    background: var(--tint-ink);
    outline: 0;
  }
  .ap span:last-of-type {
    max-width: 100%;
    text-align: center;
    font-size: var(--t-micro);
    font-weight: 500;
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
    overflow-wrap: anywhere;
  }
  .ap small {
    font-size: var(--t-micro);
    color: var(--mute);
    line-height: 1.2;
  }
  .ap.mine {
    background: var(--tint2);
  }
  .dim {
    opacity: 0.22;
  }
  /* With an app in hand every door is one to open or close for it. */
  .go:hover {
    background: var(--tint-ink);
  }
  .hit {
    position: absolute;
    inset: 0;
    z-index: 2;
    display: block;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    cursor: pointer;
  }
  .hit i {
    position: absolute;
    left: calc(var(--edge) + 8px);
    top: 0;
    display: grid;
    place-items: center;
    width: 24px;
    height: 24px;
    border-radius: 50%;
    background: var(--surface);
    color: var(--mute);
    box-shadow: inset 0 0 0 1.5px var(--line), 0 0 0 3px var(--bg-page);
  }
  .hit.on i {
    background: var(--ink);
    color: var(--bg-page);
  }
  .bar {
    position: sticky;
    bottom: var(--s4);
    z-index: 4;
    display: flex;
    align-items: center;
    gap: var(--s4);
    min-height: 64px;
    padding: 10px 10px 10px 14px;
    border-radius: var(--r-lg);
    background: var(--raised);
    box-shadow: 0 10px 30px -10px rgba(0, 0, 0, 0.5);
    animation: rise 0.3s var(--ease) both;
  }
  .bt {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 14px;
    flex: 1;
    min-width: 0;
  }
  .bt b {
    font-size: var(--t-body);
    font-weight: 600;
  }
  .bar .fa {
    width: 28px;
    height: 28px;
    background: color-mix(in oklch, var(--ink) 14%, var(--raised));
    box-shadow: 0 0 0 2px var(--raised);
  }
  .bar .fa.gone {
    opacity: 0.5;
    text-decoration: line-through;
  }
  .bar .fa.big {
    width: 40px;
    height: 40px;
  }
  .sw-l {
    display: inline-flex;
    align-items: center;
    gap: 8px;
  }
  .ba {
    display: flex;
    align-items: center;
    gap: 6px;
    flex: none;
  }
  .ba a {
    text-decoration: none;
  }
  @container sheet (max-width: 620px) {
    .bar {
      flex-wrap: wrap;
      gap: 10px;
    }
    .bt {
      flex: 1 1 60%;
    }
    .ba {
      width: 100%;
    }
    .ba :last-child {
      margin-left: auto;
    }
    /* Clear of the agent's face in the corner. */
    .board .bar {
      bottom: 92px;
    }
    .as {
      grid-template-columns: repeat(auto-fill, minmax(4.125rem, 1fr));
    }
    .ap {
      padding-inline: 0;
    }
  }
</style>
