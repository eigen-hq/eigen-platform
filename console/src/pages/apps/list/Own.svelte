<script lang="ts">
  // People's own apps, for admins (E-500), as the body of a sheet: who may
  // start them, then each person with their apps, what each reaches past its
  // walls, what the person's apps spent on AI this month, and an End for each.
  import { api, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { money } from "../../../lib/deploy";
  import { logoKeys, mark } from "../../../lib/logos";
  import { visit } from "../../../lib/visit";
  import { itemPath } from "../../../lib/route";
  import { plural } from "../../../lib/text";
  import { ago } from "../../../lib/time";
  import Failure from "../../../lib/ui/Failure.svelte";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import Seg from "../../../ds/page/Seg.svelte";
  import Bar from "../../../ds/viz/Bar.svelte";
  import { lower } from "../../../lib/weeklog";
  import { appStatus } from "../../../lib/phase";

  type View = components["schemas"]["OwnApps"];
  type OwnApp = View["apps"][number];

  let view = $state<View | null>(null);
  let failed = $state<unknown>("");
  let failedDoing = $state("reading people's own apps");
  // The app whose End waits for a second click, and the ones ending.
  let ending = $state("");
  let ended = $state<string[]>([]);
  let busy = $state(false);

  async function load(from = api) {
    try {
      view = must(await from.GET("/v0/own-apps"));
      failed = "";
    } catch (e) {
      failedDoing = "reading people's own apps";
      failed = e;
    }
  }
  $effect(() => {
    const reload = visit(load);
    reload.run();
    const t = setInterval(reload.run, 15000);
    return () => (clearInterval(t), reload.stop());
  });

  // Each person with their apps, the one with the most first.
  const people = $derived.by(() => {
    const by = new Map<string, OwnApp[]>();
    for (const a of view?.apps ?? []) by.set(a.owner, [...(by.get(a.owner) ?? []), a]);
    return [...by].sort((x, y) => y[1].length - x[1].length || x[0].localeCompare(y[0]));
  });

  async function act(doing: string, f: () => Promise<void>) {
    if (busy) return;
    busy = true;
    failed = "";
    try {
      await f();
    } catch (e) {
      failedDoing = doing;
      failed = e;
    } finally {
      busy = false;
    }
  }
  const end = (a: OwnApp) =>
    act(`ending ${a.title}`, async () => {
      must(await api.DELETE("/v0/apps/{name}", { params: { path: { name: a.name }, query: { deleteData: true, reason: `ended ${a.owner}'s own app from the overview of own apps` } } }));
      ended = [...ended, a.name];
      ending = "";
    });
  const setWho = (who: "admins" | "everyone") =>
    act("changing who may start own apps", async () => {
      if (!view || view.policy.who === who) return;
      view.policy = must(await api.PUT("/v0/own-apps/policy", { body: { who } }));
    });
  const initials = (name: string) => name.replace(/[^\p{L}\p{N} ]/gu, " ").trim().split(/\s+/).map((w) => w[0]).join("").slice(0, 2).toUpperCase() || "?";
  const reaches = (a: OwnApp) => (a.reaches.length ? `Reaches ${a.reaches.join(", ")}` : "Reaches nothing past its own walls");
</script>

{#if view}
  <p class="says">{view.apps.length ? `${plural(view.apps.length, "app")} of ${plural(people.length, "person", "people")}, ` : "None yet, "}at most {view.perPerson} each. Each runs in its own sandbox and opens only for its owner.</p>
  {#if failed}<Failure error={failed} doing={failedDoing} onretry={() => load()} />{/if}

  <div class="card">
    {#if view.policy.who === "admins" && view.policy.missing.length}
      <Row icon="team" title="Everyone may start own apps" note="Not yet: the cell lacks {view.policy.missing.join('; ')}" />
    {:else}
      <Row icon="team" title="Everyone may start own apps" note={view.policy.who === "everyone" ? "Each reaches only what its owner allowed" : "Only admins start them now"}>
        {#snippet trail()}<Seg bind:value={() => view!.policy.who, (w) => setWho(w)} options={[["admins", "Off"], ["everyone", "On"]]} label="Everyone may start own apps" />{/snippet}
      </Row>
    {/if}
  </div>

  {#each people as [owner, mine] (owner)}
    {@const spent = view.spent[owner] ?? 0}
    {@const hot = !!view.limit && spent >= view.limit}
    <h3 class="who">
      <span class="mt neu face" aria-hidden="true">{initials(owner)}</span>
      <span class="nm">{owner}<small>{mine.length} of {view.perPerson} own apps</small></span>
      <span class="ai">
        <small class:hot>{money(spent, view.currency)}{view.limit ? ` of ${money(view.limit, view.currency)}` : ""} on AI this month</small>
        {#if view.limit}<Bar pct={(spent / view.limit) * 100} bad={hot} label="{owner}'s own apps spent {money(spent, view.currency)} of {money(view.limit, view.currency)} on AI this month" />{/if}
      </span>
    </h3>
    <div class="card">
      {#each mine as a (a.name)}
        {@const gone = ended.includes(a.name)}
        <Row title={a.title} note="Since {ago(a.since)}{a.phase && a.phase !== 'Ready' ? `, ${lower(appStatus(a.phase as Parameters<typeof appStatus>[0]).label)}` : ''} · {reaches(a)}" off={gone}>
          {#snippet lead()}<AppIcon title={a.title} mark={mark(logoKeys({ name: a.name, title: a.title }))} size={32} />{/snippet}
          {#snippet trail()}
            {#if gone}<a class="lk" href="/changes">Ending: see Changes</a>
            {:else if ending !== a.name}
              <a class="lk" href={itemPath("/apps", a.name)}>Open ›</a>
              <button class="b" onclick={() => (ending = a.name)}>End</button>
            {/if}
          {/snippet}
        </Row>
        {#if ending === a.name && !gone}
          <div class="sure">
            <p>Its data goes with it: the platform keeps no backup of own apps.</p>
            <span><button class="b p" disabled={busy} onclick={() => end(a)}>End {a.title}</button><button class="b" disabled={busy} onclick={() => (ending = "")}>Keep it</button></span>
          </div>
        {/if}
      {/each}
    </div>
  {/each}
{:else if failed}
  <Failure error={failed} doing={failedDoing} onretry={() => load()} />
{:else}
  <p class="says">Reading people's own apps …</p>
{/if}

<style>
  .says {
    margin: 0 0 var(--s3);
    font-size: var(--t-sm);
    color: var(--mute);
    line-height: 1.45;
  }
  .card {
    padding: 4px 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .who {
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr) minmax(140px, 220px);
    align-items: center;
    gap: 12px;
    margin: var(--s4) 0 var(--s2);
    font-size: var(--t-cap);
    font-weight: 600;
  }
  .face {
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
    border-radius: 50%;
    font-size: var(--t-micro);
    font-weight: 600;
  }
  .nm small,
  .ai small {
    display: block;
    font-weight: 400;
    color: var(--mute);
    font-size: var(--t-cap);
  }
  .ai {
    display: grid;
    gap: 4px;
    text-align: right;
  }
  .ai small.hot {
    color: var(--bad);
  }
  .sure {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 8px 12px;
    padding: 0 0 10px 44px;
  }
  .sure p {
    margin: 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .sure span {
    display: flex;
    gap: 8px;
  }
  @media (max-width: 560px) {
    .who {
      grid-template-columns: 32px minmax(0, 1fr);
    }
    .ai {
      grid-column: 1 / -1;
      text-align: left;
    }
    .sure {
      padding-left: 0;
    }
  }
</style>
