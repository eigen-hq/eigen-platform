<script lang="ts">
  // One agent of the team (E-552, E-577): what it takes on, for which apps,
  // and where it stops and asks. Its work and its settings are on Agents.
  import { logoKeys, mark } from "../../lib/logos";
  import { companyApps, type Agent, type App } from "../../lib/team";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import Mascot from "@cell/ui/Mascot.svelte";

  let { a, apps }: { /** Absent for whoever may not read the agents, an auditor. */ a?: Agent; apps: App[] } = $props();
  const DOES: Record<string, [IconName, string]> = { diagnose: ["wrench", "Repairs"], ask: ["chat", "Answers"], request: ["search", "Finds apps"], alert: ["bell", "Checks alarms"], package: ["apps", "Packs apps"], round: ["todo", "routine check"] };
  const its = $derived(a ? companyApps(apps).filter((x) => a!.apps.includes("*") || a!.apps.includes(x.name)) : []);
</script>

<div class="ag" class:off={a?.paused}>
  <Mascot mood={a?.paused ? "neutral" : "happy"} size={72} ring />
  {#if a?.paused}<b>Paused</b>{/if}
  {#if a}
    <ul aria-label="What it does">{#each a.kinds as k (k)}{@const [icon, word] = DOES[k] ?? (["todo", k] as const)}<li><i><Icon name={icon} size={18} /></i>{word}</li>{/each}</ul>
    <span class="ap" role="img" aria-label="For {a.apps.includes('*') ? 'every app' : its.map((x) => x.title || x.name).join(', ')}">{#each its.slice(0, 14) as x (x.name)}<AppIcon title={x.title || x.name} mark={mark(logoKeys(x))} size={26} />{/each}{#if its.length > 14}<em>+{its.length - 14}</em>{/if}</span>
    <div class="go"><a class="b" href="/access">{a.askFirst?.length ? `Asks before ${new Intl.ListFormat("en").format(a.askFirst.map((k) => ({ update: "updates", restart: "restarts", call: "calls in apps" })[k] ?? k))}` : "What it does alone"}</a><a class="b p" href="/agents">Its work</a></div>
  {:else}<p>It signs in with a password the platform keeps.</p>{/if}
</div>

<style>
  .ag {
    display: grid;
    justify-items: center;
    gap: var(--s4);
    padding: var(--s5) var(--s4);
    border-radius: var(--r-lg);
    background: var(--bg-page);
    text-align: center;
  }
  ul {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: var(--s3);
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: grid;
    justify-items: center;
    gap: 6px;
    width: 84px;
    font-size: var(--t-cap);
    font-weight: 600;
  }
  i {
    display: grid;
    place-items: center;
    width: 44px;
    height: 44px;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
  }
  .off i {
    background: var(--bg-page);
    color: var(--mute);
  }
  .ap {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: center;
    gap: 5px;
    max-width: 320px;
  }
  em {
    font-style: normal;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .go {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 6px;
  }
  .go a {
    text-decoration: none;
  }
  p {
    margin: 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
</style>
