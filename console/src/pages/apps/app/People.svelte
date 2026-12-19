<script lang="ts">
  // Who uses an app and who may (E-578): the faces of those who may, inside
  // the line that says who that is; filled for who came lately, hollow for
  // who stayed away. Under them how busy each day was, and where it failed.
  import { api, must } from "../../../lib/api/client";
  import { useLine } from "../../../lib/apps";
  import { made } from "../../../lib/deploy";
  import { word, Word } from "../../../lib/soul";
  import { initials } from "../../../lib/team";
  import { plural } from "../../../lib/text";
  import Icon from "../../../ds/Icon.svelte";
  import Section from "../../../ds/page/Section.svelte";
  import Bars from "./Bars.svelte";
  import type { AppPage } from "./page.svelte";

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
  const b = $derived(s.bound);
  const may = $derived(app.owner ? [app.owner] : (b?.mayOpen ?? []));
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
            : "Nobody came this month"
        : s.seen === 0 ? "Nobody used it in 30 days" : useLine(s.use) || s.who,
  );
  const groups = $derived([...new Set(app.groups)]);
  // Who has an account goes in, also whoever comes next; a group's members, or one person.
  const grows = $derived(!app.owner && !app.open && !app.firstSignIn.pending && s.admin);
  const until = $derived(app.owner && app.expiresAt ? new Date(app.expiresAt).toLocaleDateString("en-GB", { day: "numeric", month: "long" }) : "");
</script>

{#snippet face(u: string, i: number, off: boolean)}<span class="p" class:off title="{s.names[u] ?? u}{known ? (off ? ', not here in 30 days' : ', here within 30 days') : ''}"><span class="fa" style:--j={i}>{initials(s.names[u] ?? u)}</span><small>{first(u)}</small></span>{/snippet}

<Section icon="team" title="People" {statement}>
  {#snippet link()}{#if s.admin && !app.owner}<button class="lk" onclick={() => s.show("access")}>Change access ›</button>{/if}{/snippet}
  {#if may.length || statement !== s.who}
    <div class="ring" class:open={app.open}>
      <span class="by">{#each groups as g (g)}<a href="/team"><Icon name="team" size={13} />{g}</a>{:else}<span><Icon name={app.owner ? "user" : app.open ? "globe" : "team"} size={13} />{app.owner ? (s.mine ? "Your own app" : "A personal app") : s.who}</span>{/each}</span>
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
    </div>
  {/if}
  {#if s.week && app.url}
    <div class="wk"><span class="ax-cap">How busy it was</span><Bars days={s.week.use} down={s.week.down} numbers={false} label="Requests to {s.title} through its address on each of the last seven days" /></div>
  {/if}
  {#if until}<p class="small until">Goes after {until}, unless it is opened.</p>{/if}
  {#if s.actsFor || (app.owner && s.admin)}
    <div class="ax-pills">
      {#if s.actsFor}<button class="ax-pill" onclick={() => s.show("acts")}><Icon name="robot" size={15} />In people's names{s.links ? `: ${plural(s.links, "link")}` : ""}</button>{/if}
      {#if app.owner && s.admin}<button class="ax-pill" title="Others can use it then, after an admin's OK" onclick={() => s.toDeploy(async () => made(must(await api.POST("/v0/deploys", { body: { kind: "app", app: app.name } }))))}><Icon name="team" size={15} />Make it a company app</button>{/if}
    </div>
  {/if}
</Section>

{#snippet more()}<button class="p next" title="Who else may go in" aria-label="Who else may go in" onclick={() => s.show("access")}><span class="fa"><Icon name="plus" size={13} /></span></button>{/snippet}

<style>
  .ring {
    position: relative;
    display: flex;
    flex-wrap: wrap;
    gap: 14px 22px;
    margin-top: 28px;
    padding: 28px 14px 14px;
    border-radius: var(--r-lg);
    border: 1px solid var(--hl3);
  }
  .ring.open {
    border-style: dashed;
  }
  .by {
    position: absolute;
    top: -15px;
    left: 12px;
    display: flex;
    gap: 6px;
    max-width: calc(100% - 24px);
    padding: 0 4px;
    background: var(--surface);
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
    border: 1px dashed var(--hl3);
    transition: color var(--d1) var(--ease), border-color var(--d1) var(--ease);
  }
  .next:hover .fa {
    color: var(--ink);
    border-color: var(--ink);
  }
  .wk {
    display: grid;
    gap: 2px;
    margin-top: 20px;
  }
  .until {
    margin-top: 12px;
  }
</style>
