<script lang="ts">
  // People's own apps, for admins (E-500): whose each is, what it reaches
  // past its walls, what its owner's apps spent on AI, and an End for each.
  // Also who may start them.
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { money } from "../lib/deploy";
  import { newest, STALE } from "../lib/newest";
  import { itemPath } from "../lib/route";
  import { plural } from "../lib/text";
  import { ago } from "../lib/time";
  import Avatar from "../lib/ui/Avatar.svelte";
  import Button from "../lib/ui/Button.svelte";
  import Flip from "../lib/ui/Flip.svelte";
  import Logo from "../lib/ui/Logo.svelte";
  import Meter from "../lib/ui/Meter.svelte";

  type View = components["schemas"]["OwnApps"];
  type OwnApp = View["apps"][number];

  let view = $state<View | null>(null);
  let failed = $state("");
  // The app whose End waits for a second click, and the ones ending.
  let ending = $state("");
  let ended = $state<string[]>([]);
  let busy = $state(false);

  const guard = newest();
  async function load() {
    try {
      const v = await guard(api.GET("/v0/own-apps"));
      if (v === STALE) return;
      view = must(v);
      failed = "";
    } catch (e) {
      failed = e instanceof Error ? e.message : String(e);
    }
  }
  $effect(() => {
    load();
    const t = setInterval(load, 15000);
    return () => clearInterval(t);
  });

  // Each person with their apps, the one with the most first.
  const people = $derived.by(() => {
    const by = new Map<string, OwnApp[]>();
    for (const a of view?.apps ?? []) by.set(a.owner, [...(by.get(a.owner) ?? []), a]);
    return [...by].sort((x, y) => y[1].length - x[1].length || x[0].localeCompare(y[0]));
  });

  async function act(f: () => Promise<void>) {
    busy = true;
    failed = "";
    try {
      await f();
    } catch (e) {
      failed = e instanceof Error ? e.message : String(e);
    } finally {
      busy = false;
    }
  }
  const end = (a: OwnApp) =>
    act(async () => {
      must(await api.DELETE("/v0/apps/{name}", { params: { path: { name: a.name }, query: { deleteData: true, reason: `ended ${a.owner}'s own app from the overview of own apps` } } }));
      ended = [...ended, a.name];
      ending = "";
    });
  const flip = () =>
    act(async () => {
      if (!view) return;
      view.policy = must(await api.PUT("/v0/own-apps/policy", { body: { who: view.policy.who === "everyone" ? "admins" : "everyone" } }));
    });
</script>

{#if view}
  <section class="sec" aria-labelledby="h-own">
    <div class="sec-head">
      <h2 id="h-own">People's own apps</h2>
      <span>{view.apps.length ? `${plural(view.apps.length, "app")} of ${plural(people.length, "person", "people")}, ` : "None yet, "}at most {view.perPerson} each</span>
    </div>
    {#if failed}<p class="fail" role="alert">{failed}</p>{/if}

    <div class="who-may">
      <Flip on={view.policy.who === "everyone"} label="Everyone may start own apps" disabled={busy || (view.policy.who === "admins" && view.policy.missing.length > 0)} onflip={flip} />
      <span>
        <strong>{view.policy.who === "everyone" ? "Everyone starts own apps" : "Only admins start own apps"}</strong>
        {#if view.policy.who === "admins" && view.policy.missing.length}
          <small>Everyone may once the cell has what their apps need: {view.policy.missing.join("; ")}.</small>
        {:else}
          <small>Each runs in its own sandbox, reaches only what its owner allowed, and opens only for them.</small>
        {/if}
      </span>
    </div>

    {#each people as [owner, apps] (owner)}
      {@const spent = view.spent[owner] ?? 0}
      <article class="person" aria-label="{owner}'s own apps">
        <header>
          <Avatar name={owner} size={30} />
          <span class="name"><strong>{owner}</strong><small>{apps.length} of {view.perPerson} own apps</small></span>
          <span class="ai"><Meter label="AI this month" icon="spark" used={spent} limit={view.limit || undefined} hot={!!view.limit && spent >= view.limit} format={(v) => money(v, view!.currency)} /></span>
        </header>
        <ul>
          {#each apps as a (a.name)}
            {@const gone = ended.includes(a.name)}
            <li class:gone>
              <a class="app" href={itemPath("/apps", a.name)}>
                <Logo app={a} title={a.title} size={28} />
                <span class="title"><strong>{a.title}</strong><small>since {ago(a.since)}{a.phase && a.phase !== "Ready" ? `, ${a.phase.toLowerCase()}` : ""}</small></span>
              </a>
              <span class="reach">
                {#each a.reaches as r (r)}<span class="r"><span class="dot" aria-hidden="true"></span>{r}</span>{:else}<small>Reaches nothing past its own walls</small>{/each}
              </span>
              <span class="do" class:asking={ending === a.name && !gone}>
                {#if gone}
                  <a class="see" href="/changes">Ending: see Changes</a>
                {:else if ending === a.name}
                  <small class="sure">Its data goes with it: the platform keeps no backup of own apps.</small>
                  <Button kind="warn" size="sm" disabled={busy} onclick={() => end(a)}>End {a.title}</Button>
                  <Button kind="plain" size="sm" disabled={busy} onclick={() => (ending = "")}>Keep it</Button>
                {:else}
                  <Button kind="plain" size="sm" onclick={() => (ending = a.name)}>End</Button>
                {/if}
              </span>
            </li>
          {/each}
        </ul>
      </article>
    {/each}
  </section>
{/if}

<style>
  .who-may {
    display: flex;
    align-items: flex-start;
    gap: 12px;
    padding: 14px 20px;
    margin-bottom: 16px;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-card);
  }
  .who-may span,
  .name,
  .title {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }
  .who-may strong,
  .name strong,
  .title strong {
    font-weight: 500;
    color: var(--color-ink);
  }
  small {
    font-size: 12px;
    color: var(--color-muted);
  }
  .person {
    border: 1px solid var(--color-line);
    border-radius: var(--radius-card);
    margin-bottom: 12px;
    overflow: hidden;
  }
  .person header {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) minmax(180px, 260px);
    align-items: center;
    gap: 12px;
    padding: 12px 20px;
    background: var(--color-tile);
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  li {
    display: grid;
    grid-template-columns: minmax(160px, 1fr) minmax(0, 2fr) auto;
    align-items: center;
    gap: 16px;
    padding: 12px 20px;
    border-top: 1px solid var(--color-line);
  }
  li.gone {
    opacity: 0.55;
  }
  .app {
    display: flex;
    align-items: center;
    gap: 12px;
    min-width: 0;
  }
  .app:hover strong {
    text-decoration: underline;
  }
  .reach {
    display: flex;
    flex-direction: column;
    gap: 4px;
    min-width: 0;
    font-size: 13px;
    color: var(--color-text);
  }
  .r {
    display: flex;
    align-items: baseline;
    gap: 8px;
  }
  .r .dot {
    flex: none;
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--color-warn);
    transform: translateY(-1px);
  }
  .do.asking {
    grid-column: 1 / -1;
    justify-content: flex-end;
  }
  .do {
    display: flex;
    align-items: center;
    justify-content: flex-end;
    flex-wrap: wrap;
    gap: 8px;
  }
  .see {
    font-size: 12px;
    color: var(--color-muted);
    text-decoration: underline;
  }
  .sure {
    margin-right: 4px;
  }
  @media (max-width: 720px) {
    .person header,
    li {
      grid-template-columns: 1fr;
    }
    .person header {
      grid-template-columns: auto minmax(0, 1fr);
    }
    .ai {
      grid-column: 1 / -1;
    }
    .do {
      justify-content: flex-start;
    }
  }
</style>
