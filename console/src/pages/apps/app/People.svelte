<script lang="ts">
  // Who uses an app and who may (E-578): how many of those who may came,
  // how busy each day was, and the faces, filled for who signed in lately.
  import { api, must } from "../../../lib/api/client";
  import { useLine } from "../../../lib/apps";
  import { made } from "../../../lib/deploy";
  import { word, Word } from "../../../lib/soul";
  import { initials } from "../../../lib/team";
  import { plural } from "../../../lib/text";
  import Icon from "../../../ds/Icon.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import Section from "../../../ds/page/Section.svelte";
  import Bars from "./Bars.svelte";
  import type { AppPage } from "./page.svelte";

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
  const b = $derived(s.bound);
  const may = $derived(app.owner ? [app.owner] : (b?.mayOpen ?? []));
  const signed = $derived(new Set(b?.signedIn ?? []));
  const came = $derived(may.filter((u) => signed.has(u)));
  const away = $derived(b?.signedIn ? may.filter((u) => !signed.has(u)) : []);
  const row = $derived([...came, ...(b?.signedIn ? away : may)]);
  const first = (u: string) => (s.names[u] ?? u).split(/\s+/)[0]!;
  const statement = $derived(
    s.today && may.length > 1
      ? `${Word(s.today)} of ${may.length} signed in today`
      : b?.signedIn && may.length > 1
        ? came.length === may.length
          ? `All ${word(may.length)} came in the last 30 days`
          : came.length
            ? `${Word(came.length)} of ${may.length} came in the last 30 days`
            : "Nobody came in the last 30 days"
        : s.seen === 0 ? "Nobody used it in 30 days" : useLine(s.use) || s.who,
  );
  const caption = $derived(
    app.owner
      ? `A personal app${s.mine ? " of yours" : ""}${app.expiresAt ? `; it goes away after ${new Date(app.expiresAt).toLocaleDateString("en-GB", { day: "numeric", month: "long" })} unless opened` : ""}.`
      : app.open
        ? "It has no sign-in of the cell, so it cannot be limited to groups."
        : app.groups.length
          ? "Only these groups go in. Who joins one has it from the first day."
          : app.firstSignIn.pending
            ? "Until its setup is done, only the cell's admins get in."
            : "Everyone with an account goes in. Who is new in the team has it from the first day.",
  );
  const line = $derived(!b?.signedIn || !away.length ? "" : away.length <= 3 ? `Not here in 30 days: ${away.map(first).join(", ")}` : `${away.length} have not been here in 30 days`);
</script>

<Section icon="team" title="People" {statement} {caption}>
  {#snippet link()}{#if s.admin && !app.owner}<button class="lk" onclick={() => s.show("access")}>Change access ›</button>{/if}{/snippet}
  {#if s.week && app.url && !app.open}
    <Bars days={s.week.use} tall label="Visits to {s.title} through its address on each of the last seven days" />
    <p class="small">How often it was opened and used, by day: requests through its address.</p>
  {:else if s.week && app.url}
    <Bars days={s.week.use} tall label="Requests to {s.title} on each of the last seven days" />
    <p class="small">Requests through its address, by day.</p>
  {/if}
  {#if row.length > 1}
    <div class="td">
      <span class="fs" role="img" aria-label="{came.length} came in the last 30 days, {away.length} did not">{#each row.slice(0, 12) as u, i (u)}<span class="fa" class:aw={b?.signedIn && !signed.has(u)} title="{s.names[u] ?? u}{b?.signedIn ? (signed.has(u) ? ', here within 30 days' : ', not here in 30 days') : ''}" style:--j={i}>{initials(s.names[u] ?? u)}</span>{/each}{#if row.length > 12}<small>+{row.length - 12}</small>{/if}</span>
      {#if line}<small>{line}</small>{/if}
    </div>
  {/if}
  {#if app.groups.length || (!app.owner && !app.open && !app.firstSignIn.pending && statement !== s.who)}
    <div class="gs">{#each [...new Set(app.groups)] as g (g)}<a class="g" href="/team"><Icon name="check" size={12} />{g}</a>{:else}<span class="g"><Icon name="check" size={12} />Everyone with an account</span>{/each}</div>
  {/if}
  {#if app.owner && s.admin}
    <Row icon="team" title="Make it a company app" note="Others can use it then, after an admin's OK">
      {#snippet trail()}<button class="b" onclick={() => s.toDeploy(async () => made(must(await api.POST("/v0/deploys", { body: { kind: "app", app: app.name } }))))}>Start</button>{/snippet}
    </Row>
  {/if}
  {#if s.actsFor}
    <Row icon="robot" title="In people's names" note={s.links ? `${plural(s.links, "link")} to people's assistants and other apps` : "It can act as the person signed in to it"}>{#snippet trail()}<button class="lk" onclick={() => s.show("acts")}>Open ›</button>{/snippet}</Row>
  {/if}
</Section>

<style>
  .small {
    margin-top: 8px;
  }
  .td {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 12px;
    margin-top: 16px;
    padding-top: 16px;
    border-top: 1px solid var(--hl);
  }
  .td small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .fs {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px;
  }
  .fa {
    width: 26px;
    height: 26px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--ink);
    color: var(--bg-page);
    font-size: var(--t-mark);
    font-weight: 600;
    animation: pop 0.4s calc(0.25s + var(--j) * 40ms) var(--ease) both;
  }
  .fa.aw {
    background: none;
    color: var(--mute);
    box-shadow: inset 0 0 0 1px var(--hl3);
  }
  .gs {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin: 12px 0 4px;
  }
  .g {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: var(--h-s);
    padding: 0 12px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    color: var(--ink);
    font-size: var(--t-sm);
    font-weight: 500;
    text-decoration: none;
  }
  .g :global(svg) {
    color: var(--ok);
  }
</style>
