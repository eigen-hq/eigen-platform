<script lang="ts">
  // What uses an app and what it uses (E-528), from getWiring: declared by
  // the manifests and agents, and measured over a week. A plain reading
  // until the console's map is designed; the numbers are the platform's.
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import Icon from "../lib/ui/Icon.svelte";
  import Tag from "../lib/ui/Tag.svelte";

  type Wiring = components["schemas"]["Wiring"];
  type Link = components["schemas"]["WiringLink"];
  let { app, title }: { app: string; title: string } = $props();

  let view = $state<Wiring | null>(null);
  let failed = $state("");
  $effect(() => {
    let gone = false;
    api
      .GET("/v0/wiring", { params: { query: { app, range: "7d" } } })
      .then((r) => {
        if (!gone) view = must(r);
      })
      .catch((e) => {
        if (!gone) failed = e instanceof Error ? e.message : String(e);
      });
    return () => {
      gone = true;
    };
  });

  const id = $derived(`app/${app}`);
  const node = (nid: string) => view?.nodes.find((n) => n.id === nid);
  const usedBy = $derived(view?.links.filter((l) => l.to === id) ?? []);
  const uses = $derived(view?.links.filter((l) => l.from === id) ?? []);
  const icons: Record<string, "apps" | "database" | "agents" | "spark" | "user" | "cell"> = { app: "apps", database: "database", agent: "agents", model: "spark", person: "user", platform: "cell", other: "cell" };

  const ways: Record<Link["via"], string> = {
    sharedDatabase: "shares the database",
    model: "asks the model",
    platformApi: "calls the platform for its people",
    agent: "agent works on it",
    calls: "calls it through the ingress",
    tools: "their assistant calls its tools",
  };
  const units: Record<string, [string, string]> = {
    calls: ["call", "calls"],
    toolCalls: ["tool call", "tool calls"],
    actions: ["action", "actions"],
    tokens: ["token", "tokens"],
    busyMinutes: ["busy minute", "busy minutes"],
  };
  function amount(l: Link) {
    if (!l.used) return "";
    const [one, many] = units[l.used.unit] ?? [l.used.unit, l.used.unit];
    const n = l.used.count;
    let s = `${n.toLocaleString()} ${n === 1 ? one : many} this week`;
    if (l.used.peak) s += `, up to ${l.used.peak} connections at once`;
    return s;
  }
</script>

{#snippet row(l: Link, other: string)}
  {@const n = node(other)}
  <li class="row wire">
    <Icon name={icons[n?.kind ?? "other"] ?? "cell"} size={16} />
    {#if n?.kind === "app" || n?.kind === "database"}
      <a href="/apps/{other.slice(4)}">{n.title}</a>
    {:else}
      <span>{n?.title ?? other}</span>
    {/if}
    <span class="way">{ways[l.via]}</span>
    {#if l.declared}<Tag>declared</Tag>{/if}
    <span class="num">{amount(l)}</span>
  </li>
{/snippet}

{#if failed}
  <p class="note">The wiring could not be read: {failed}. Reload the page to try again.</p>
{:else if view && (usedBy.length || uses.length)}
  <section class="sec" aria-labelledby="h-wiring">
    <div class="sec-head">
      <h2 id="h-wiring">Wiring</h2>
      <span>What uses {title}, and what it uses, in the last 7 days</span>
    </div>
    {#if usedBy.length}
      <h3 class="sub">Uses {title}: what breaks without it</h3>
      <ul class="list">
        {#each usedBy as l (l.from + l.via)}{@render row(l, l.from)}{/each}
      </ul>
    {/if}
    {#if uses.length}
      <h3 class="sub">{title} uses</h3>
      <ul class="list">
        {#each uses as l (l.to + l.via)}{@render row(l, l.to)}{/each}
      </ul>
    {/if}
    {#each view.problems as p (p)}<p class="note">{p}</p>{/each}
  </section>
{/if}

<style>
  .wire {
    display: flex;
    align-items: center;
    gap: 6px 10px;
    flex-wrap: wrap;
    padding: 12px 18px;
  }
  .way {
    color: var(--color-muted);
  }
  .num {
    margin-left: auto;
    font-variant-numeric: tabular-nums;
    color: var(--color-muted);
  }
  .sub {
    font-size: 13px;
    font-weight: 600;
    margin: 14px 0 6px;
  }
  .note {
    color: var(--color-muted);
    font-size: 13px;
  }
</style>
