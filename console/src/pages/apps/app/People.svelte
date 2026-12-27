<script lang="ts">
  // Who uses an app and who may (E-578): the faces of those who may, under
  // who that is; filled for who came lately, hollow for who stayed away, and beside them who was let in from outside (E-939). Under them how busy each day was, and where it failed.
  import { api, must } from "../../../lib/api/client";
  import { unused, useLine } from "../../../lib/apps";
  import { made } from "../../../lib/deploy";
  import { itemPath } from "../../../lib/route";
  import { word, Word } from "../../../lib/soul";
  import { initials } from "../../../lib/team";
  import { groupName } from "../../../lib/groupname";
  import Icon from "@cell/ui/Icon.svelte";
  import Section from "../../../ds/page/Section.svelte";
  import Bars from "./Bars.svelte";
  import type { AppPage } from "./page.svelte";

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
  const b = $derived(s.bound);
  const may = $derived(app.owner ? [app.owner] : (b?.mayOpen ?? []));
  const guests = $derived(b?.guests ?? []);
  const signed = $derived(new Set(b?.signedIn ?? []));
  const known = $derived(!!b?.signedIn && !app.owner);
  const came = $derived(known ? may.filter((u) => signed.has(u)) : may);
  const away = $derived(known ? may.filter((u) => !signed.has(u)) : []);
  const first = (u: string) => (s.names[u] ?? u).split(/\s+/)[0]!;
  const statement = $derived(
    s.today && may.length > 1
      ? `${Word(s.today)} of ${may.length} signed in today`
      : known && may.length > 1
        ? came.length === may.length
          ? `All ${word(may.length)} came this month`
          : came.length
            ? `${Word(came.length)} of ${may.length} came this month`
            : unused(s.use)
        : s.seen === 0 ? unused(s.use) : useLine(s.use) || s.who,
  );
  const groups = $derived([...new Set(app.groups)]);
  // Who has an account goes in, also whoever comes next; a group's members, or one person.
  const grows = $derived(!app.owner && !app.open && !app.firstSignIn.pending && s.admin);
  const until = $derived(app.owner && app.expiresAt ? new Date(app.expiresAt).toLocaleDateString("en-GB", { day: "numeric", month: "long" }) : "");
</script>

{#snippet face(u: string, i: number, off: boolean)}<span class="p" class:off title="{s.names[u] ?? u}{known ? (off ? ', not here in 30 days' : ', here within 30 days') : ''}"><span class="fa" style:--j={i} data-i={initials(s.names[u] ?? u)}></span><small>{first(u)}</small></span>{/snippet}

<Section icon="team" title="People" {statement}>
  {#snippet link()}{#if s.admin && !app.owner}<button class="lk" onclick={() => s.show("access")}>Change access ›</button>{/if}{/snippet}
  {#if may.length || guests.length || statement !== s.who}
    <div class="ring">
      <span class="by">{#each groups as g (g)}<a href="/team"><Icon name="team" size={13} />{groupName(g)}</a>{:else}<span><Icon name={app.owner ? "user" : app.open ? "globe" : "team"} size={13} />{app.owner ? (s.mine ? "Your own app" : "A personal app") : s.who}</span>{/each}</span>
      {#if may.length}
        <div class="gr">
          {#if away.length && came.length}<span class="ax-cap">This month</span>{/if}
          <div class="fs">{#each came.slice(0, 14) as u, i (u)}{@render face(u, i, false)}{/each}{#if came.length > 14}<span class="p"><span class="fa plus">+{came.length - 14}</span></span>{/if}
          {#if !away.length && grows}{@render more()}{/if}</div>
        </div>
        {#if away.length}
          <div class="gr">
            <span class="ax-cap">30 days away</span>
            <div class="fs">{#each away.slice(0, 7) as u, i (u)}{@render face(u, came.length + i, true)}{/each}{#if away.length > 7}<span class="p off"><span class="fa">+{away.length - 7}</span></span>{/if}
              {#if grows}{@render more()}{/if}</div>
          </div>
        {/if}
      {/if}
      {#if guests.length}
        <div class="gr">
          <span class="ax-cap">From outside</span>
          <div class="fs">{#each guests.slice(0, 7) as g, i (g.username)}<a class="p" href={itemPath("/team", g.username)} title="{g.name || g.username}, from outside"><span class="fa" style:--j={may.length + i} data-i={initials(g.name || g.username)}></span><small>{(g.name || g.username).split(/\s+/)[0]}</small></a>{/each}{#if guests.length > 7}<a class="p" href="/team"><span class="fa plus">+{guests.length - 7}</span></a>{/if}</div>
        </div>
      {/if}
    </div>
  {/if}
  <!-- After the faces above it, else they push it down. -->
  {#if s.week && app.url && (b || s.whole || !s.sees)}
    <div class="wk"><span class="ax-cap">How busy it was</span><Bars days={s.week.use} down={s.week.down} small label="Requests to {s.title} through its address on each of the last seven days" /></div>
  {:else if app.owner && app.url && s.admin && !s.whole}
    <!-- What stands below it here waits where it will be. -->
    <div class="wk coming" aria-hidden="true"><span class="ax-cap">How busy it was</span><Bars days={[0, 0, 0, 0, 0, 0, 0]} down={[]} small label="" /></div>
  {/if}
  {#if until}<p class="small until">Goes after {until}, unless it is opened.</p>{/if}
  {#if app.owner && s.admin}
    <div class="ax-pills">
      <button class="ax-pill" title="Others can use it then, after an admin's OK" onclick={() => s.toDeploy(async () => made(must(await api.POST("/v0/deploys", { body: { kind: "app", app: app.name } }))))}><Icon name="team" size={15} />Make it a company app</button>
    </div>
  {/if}
</Section>

{#snippet more()}<button class="p next" title="Who else may go in" aria-label="Who else may go in" onclick={() => s.show("access")}><span class="fa"><Icon name="plus" size={13} /></span></button>{/snippet}

<style>
  .ring {
    display: flex;
    flex-wrap: wrap;
    gap: 14px 22px;
    margin-top: var(--s3);
    padding: 14px;
    border-radius: var(--r-lg);
    background: color-mix(in oklch, var(--bg-page) 45%, transparent);
  }
  .by {
    flex-basis: 100%;
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .by > * {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-height: var(--h-s);
    padding: 2px 12px 2px 10px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    color: var(--ink);
    font-size: var(--t-sm);
    font-weight: 500;
    line-height: 1.3;
    text-decoration: none;
  }
  .by :global(svg) {
    flex: none;
    color: var(--mute);
  }
  .gr {
    display: grid;
    align-content: start;
    gap: 8px;
  }
  .gr:empty {
    display: none;
  }
  .fs {
    display: flex;
    flex-wrap: wrap;
    gap: 10px 4px;
    margin-left: -3px;
  }
  .p {
    display: grid;
    justify-items: center;
    align-content: start;
    gap: 4px;
    width: 42px;
    padding: 0;
    background: none;
  }
  .p small {
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    font-size: var(--t-micro);
    line-height: 1.35;
  }
  .fa {
    width: 36px;
    height: 36px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--ink);
    color: var(--bg-page);
    font-size: var(--t-cap);
    font-weight: 600;
    animation: pop 0.4s calc(0.2s + var(--j, 8) * 40ms) var(--ease) both;
  }
  .fa.plus {
    background: var(--bg-page);
    color: var(--ink);
  }
  .off .fa {
    background: none;
    color: var(--mute);
    box-shadow: inset 0 0 0 1px var(--hl3);
  }
  .off small {
    color: var(--mute);
  }
  .next .fa {
    background: none;
    color: var(--mute);
    box-shadow: inset 0 0 0 1px var(--hl);
    transition: color var(--d1) var(--ease), box-shadow var(--d1) var(--ease);
  }
  .next:hover .fa {
    color: var(--ink);
    box-shadow: inset 0 0 0 1px var(--hl3);
  }
  .wk {
    display: grid;
    gap: 2px;
    margin-top: 20px;
  }
  .coming {
    visibility: hidden;
  }
  .until {
    margin-top: 12px;
  }
</style>
