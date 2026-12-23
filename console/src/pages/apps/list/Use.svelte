<script lang="ts">
  // How much the apps are used (E-552, E-569): the people of 30 days as
  // bars; under them the apps hardly anyone opens, each with who opened it
  // among those who may, and the ones asleep, each one tap from waking.
  import type { components } from "../../../lib/api/schema";
  import { hardlyUsed, pausedLine, pauseMeans, useLine } from "../../../lib/apps";
  import { logoKeys, mark } from "../../../lib/logos";
  import { plural } from "../../../lib/text";
  import Failure from "../../../lib/ui/Failure.svelte";
  import { ask } from "../../../shell/ask.svelte";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Icon from "../../../ds/Icon.svelte";
  import Section from "../../../ds/page/Section.svelte";
  import Swarm from "../../../ds/viz/Swarm.svelte";

  type S = components["schemas"];
  type App = S["App"];
  let {
    apps,
    use,
    admin,
    changing,
    onpause,
  }: {
    apps: App[];
    use: Map<string, S["MappedApp"]["use"]>;
    admin: boolean;
    /** Whether a pause or a start of the app is on its way. */
    changing: (a: App) => boolean;
    onpause: (a: App, on: boolean) => Promise<unknown>;
  } = $props();

  const title = (a: App) => a.title || a.name;
  const used = $derived(
    apps
      .flatMap((a) => {
        const u = use.get(a.name);
        return u?.signedIn === undefined ? [] : [{ a, u, n: u.signedIn }];
      })
      .sort((x, y) => y.n - x.n || title(x.a).localeCompare(title(y.a))),
  );
  const few = $derived(used.filter((x) => hardlyUsed(x.u) && x.a.phase !== "Paused"));
  const paused = $derived(apps.filter((a) => a.phase === "Paused"));
  const says = $derived([few.length && `${few.length} hardly used`, paused.length && `${paused.length} asleep`].filter(Boolean).join(", ") || "Every app is in use");
  const SHOW = 4;
  let all = $state(false);

  let asking = $state("");
  let failed = $state<Record<string, unknown>>({});
  async function set(a: App, on: boolean) {
    asking = "";
    delete failed[a.name];
    try {
      await onpause(a, on);
    } catch (e) {
      failed[a.name] = e;
    }
  }
</script>

<!-- Before anyone came to a new app there is nothing to tell. -->
{#if few.length || paused.length || used.some((x) => x.n)}
  <Section icon="team" title="People in 30 days" statement={says} wide={used.length > 6}>
    <Swarm label="People who signed in within 30 days, by app" apps={used.map((x) => ({ title: title(x.a), mark: mark(logoKeys(x.a)), n: x.n, low: hardlyUsed(x.u), href: `/apps/${encodeURIComponent(x.a.name)}`, note: useLine(x.u) }))} />
    {#if few.length + paused.length}
      <ul class="idle">
        {#each few.slice(0, all ? 99 : SHOW) as x (x.a.name)}
          {@const t = title(x.a)}
          <li class:on={asking === x.a.name}>
            <a href="/apps/{encodeURIComponent(x.a.name)}" aria-label="{t}: {x.u.mayOpen ? `${x.n} of ${plural(x.u.mayOpen, 'person', 'people')} opened it` : useLine(x.u)}">
              <AppIcon title={t} mark={mark(logoKeys(x.a))} size={32} />
              <span class="n"><b>{t}</b>
                {#if x.u.mayOpen}<span class="ppl" aria-hidden="true">{#each { length: Math.min(40, x.u.mayOpen) } as _, k (k)}<i class:in={k < x.n}></i>{/each}{#if x.u.mayOpen > 40}<small>{x.n} of {x.u.mayOpen}</small>{/if}</span>{/if}
              </span>
            </a>
            {#if changing(x.a)}<span class="okm">Pausing</span>
            {:else if asking !== x.a.name}
              {#if ask.can}<button class="b q" aria-label="Ask whether to keep {t}" title="Ask whether to keep it" onclick={() => ask.open(`Hardly anyone uses ${t}. Should we keep it?`, t)}><Icon name="chat" size={14} /></button>{/if}
              {#if admin && !x.a.owner && !x.a.copyOf && !x.a.cutOff}<button class="b" aria-label="Pause {t}" onclick={() => (asking = x.a.name)}><Icon name="moon" size={14} />Pause</button>{/if}
            {:else}
              <p>{pauseMeans(t, x.u.memory)}</p>
              <button class="b p" onclick={() => set(x.a, true)}>Yes, pause</button><button class="b" onclick={() => (asking = "")}>Cancel</button>
            {/if}
          </li>
          {#if failed[x.a.name]}<li class="f"><Failure error={failed[x.a.name]} doing="pausing {t}" onretry={() => set(x.a, true)} /></li>{/if}
        {/each}
        {#each paused as a (a.name)}
          <li>
            <a href="/apps/{encodeURIComponent(a.name)}" title={pausedLine(a.paused)}><AppIcon title={title(a)} mark={mark(logoKeys(a))} state="sleep" size={32} /><span class="n"><b>{title(a)}</b></span></a>
            {#if changing(a)}<span class="okm">Waking</span>{:else if admin}<button class="b" aria-label="Start {title(a)}" onclick={() => set(a, false)}><Icon name="sun" size={14} />Start</button>{/if}
          </li>
          {#if failed[a.name]}<li class="f"><Failure error={failed[a.name]} doing="starting {title(a)}" onretry={() => set(a, false)} /></li>{/if}
        {/each}
      </ul>
      {#if few.length > SHOW && !all}<button class="lk" onclick={() => (all = true)}>{few.length - SHOW} more ›</button>{/if}
    {/if}
  </Section>
{/if}

<style>
  .idle {
    list-style: none;
    margin: var(--s4) 0 0;
    padding: 0;
    display: grid;
  }
  li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    padding: 6px 0;
  }
  li a {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: 12px;
    color: inherit;
    text-decoration: none;
  }
  .n {
    min-width: 0;
    display: grid;
    gap: 5px;
  }
  .n b {
    font-size: var(--t-sm);
    font-weight: 600;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  /* Everyone who may open it, the ones who did lit. */
  .ppl {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 3px;
  }
  .ppl i {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: color-mix(in oklch, var(--ink) 15%, transparent);
  }
  .ppl i.in {
    background: var(--ink);
  }
  :global(:root[data-lv]) .ppl i.in {
    background: var(--g1);
    box-shadow: 0 0 7px color-mix(in oklch, var(--g1) 70%, transparent);
  }
  .on {
    padding: var(--s3);
    margin: 4px calc(var(--s3) * -1);
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .on a {
    flex-basis: 100%;
  }
  .on p {
    flex-basis: 100%;
    margin: 4px 0;
    font-size: var(--t-sm);
    line-height: 1.4;
    color: var(--t2);
  }
  .f {
    display: block;
  }
  .lk {
    margin-top: var(--s2);
    padding: 0;
    background: none;
    font-size: var(--t-sm) !important;
    color: var(--link) !important;
  }
</style>
