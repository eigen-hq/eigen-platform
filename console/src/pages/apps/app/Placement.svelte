<script lang="ts">
  // Where an app runs and why (E-350): the cell's sites as zones, each
  // machine in it; the app's machines lit, the ones its placement rules
  // out faded. People choose in their words ("keep it in Germany", "only
  // machines we trust"); an admin's choice is a change of the app.
  import type { components } from "../../../lib/api/schema";
  import { obj } from "../../../lib/change";
  import { machineName } from "../../../lib/text";
  import Icon from "../../../ds/Icon.svelte";
  import Failure from "../../../lib/ui/Failure.svelte";

  type App = components["schemas"]["App"];
  type Node = components["schemas"]["Node"];
  type Placement = { site?: string; sensitive?: boolean };
  let { app, nodes, admin, asked, propose }: { app: App; nodes: Node[]; admin: boolean; asked: boolean; propose: (p: Placement, reason: string) => Promise<void> } = $props();

  const spec = $derived(obj(app.spec));
  const placement = $derived(obj(spec.placement) as Placement);
  const archs = $derived((spec.architectures as string[] | undefined) ?? []);
  const title = $derived(app.title || app.name);
  // The same rule as cell.Allows.
  const allows = (p: Placement, m: Node) => (archs.length === 0 || archs.includes(m.arch)) && (!p.site || p.site === m.site) && (!p.sensitive || !!m.trusted) && (!app.owner || !m.trusted);
  const sites = $derived([...new Set(nodes.map((m) => m.site ?? ""))].sort((a, b) => (a === "" ? 1 : b === "" ? -1 : a.localeCompare(b))));
  const runs = $derived(nodes.filter((m) => m.apps.includes(app.name)).map((m) => m.name));
  const data = $derived(app.data?.machines ?? []);
  // Copies on machines the placement rules out, which the cell moves.
  const astray = $derived(
    data.filter((d) => {
      const m = nodes.find((n) => n.name === d);
      return (placement.site && m?.site !== placement.site) || (placement.sensitive && !m?.trusted);
    }),
  );
  const why = $derived.by(() => {
    const parts: string[] = [];
    if (placement.site) parts.push(`stays in ${placement.site}`);
    if (placement.sensitive) parts.push("holds sensitive data, so only trusted machines take it");
    if (app.owner) parts.push("is a personal app, never on a trusted machine");
    if (archs.length === 1) parts.push(`runs on ${archs[0]} machines only`);
    return parts.length ? `${title} ${parts.join("; ")}.` : `${title} may run on any machine with room.`;
  });

  // The draft an admin edits, and what it would do.
  let editing = $state(false);
  let site = $state("");
  let sensitive = $state(false);
  let error = $state<unknown>(null);
  let sending = $state(false);
  function edit() {
    site = placement.site ?? "";
    sensitive = !!placement.sensitive;
    error = null;
    editing = true;
  }
  const draft = $derived<Placement>({ site: site || undefined, sensitive });
  const fits = $derived(nodes.filter((m) => m.ready && allows(draft, m)));
  const moves = $derived(
    runs.filter((r) => {
      const m = nodes.find((n) => n.name === r);
      return m && !allows(draft, m);
    }),
  );
  const same = $derived((placement.site ?? "") === site && !!placement.sensitive === sensitive);
  const effect = $derived.by(() => {
    if (same) return "";
    if (!fits.length) return "No ready machine fits this. Give a machine its site or trust under Machines first.";
    const to = fits.map((m) => machineName(m.name)).join(" or ");
    if (!moves.length) return `${title} stays where it is; from now on only ${to} may take it.`;
    const copy = app.data && app.data.volumes > 0 ? `, and its data (up to ${app.data.size.replace(/i$/, "B")}) is copied there` : "";
    return `${title} moves from ${moves.map(machineName).join(", ")} to ${to}${copy}. It is away for about a minute.`;
  });
  async function send() {
    if (sending || same) return;
    sending = true;
    error = null;
    try {
      const words = [site ? `stays in ${site}` : "any site", sensitive ? "trusted machines only" : ""].filter(Boolean).join(", ");
      await propose({ site: site || undefined, sensitive: sensitive || undefined }, `where it runs: ${words} (console)`);
      editing = false;
    } catch (e) {
      error = e;
    } finally {
      sending = false;
    }
  }
  const shown = $derived(editing ? draft : placement);
</script>

<div class="ap-h">
  <div class="ap-s">
    {#if placement.site || placement.sensitive || app.owner || archs.length === 1}<span class="ap-n">{why}</span>{/if}
    <span class="ap-z"><span class="zs {runs.length ? 'ok' : 'none'}"><i></i>{runs.length ? `Runs on ${runs.map(machineName).join(", ")}` : "On no machine right now"}</span>{#if data.length}<span>its data on {data.map(machineName).join(" and ")}</span>{/if}</span>
  </div>
  {#if admin && !app.copyOf && !asked && !editing}<span class="ap-a"><button class="b" onclick={edit}>Change</button></span>{/if}
</div>

<div class="zones" role="list" aria-label="Sites and machines">
  {#each sites as s (s)}
    <div class="zone" class:none={!s} role="listitem">
      <span class="zl"><Icon name={s ? "map" : "server"} size={14} /><b>{s || "No site named"}</b></span>
      <div class="ms">
        {#each nodes.filter((m) => (m.site ?? "") === s) as m (m.name)}
          {@const here = runs.includes(m.name)}
          <span class="m" class:here class:out={!allows(shown, m)} class:down={!m.ready} title={allows(shown, m) ? (here ? `${title} runs here` : "may take it") : "ruled out"}>
            <span class="mt neu"><Icon name="server" /></span>
            <span class="mn"><b>{machineName(m.name)}</b><small>{here ? "runs it" : allows(shown, m) ? "may take it" : "ruled out"}{data.includes(m.name) ? " · its data" : ""}</small></span>
            {#if m.trusted}<span class="lock" title="Trusted with sensitive data"><Icon name="lock" size={12} /></span>{/if}
          </span>
        {/each}
      </div>
    </div>
  {/each}
</div>
{#if astray.length}<p class="ax-note bad">A copy of its data is still on {astray.map(machineName).join(", ")}, where it may no longer be: the cell moves it.</p>{/if}

{#if admin && !app.copyOf}
  {#if asked}<p class="ax-note">A change of where it runs is on its way.</p>
  {:else if editing}
    <div class="ax-form gap">
      <span class="ax-fl">Runs in
        <span class="ax-chips">
          <button type="button" class:on={!site} onclick={() => (site = "")}>Any site</button>
          {#each sites.filter(Boolean) as s (s)}<button type="button" class:on={site === s} onclick={() => (site = s)}>{s}</button>{/each}
        </span>
      </span>
      {#if !app.owner}
        <span class="ax-fl">Its data
          <span class="ax-chips">
            <button type="button" class:on={!sensitive} onclick={() => (sensitive = false)}>Ordinary</button>
            <button type="button" class:on={sensitive} onclick={() => (sensitive = true)}><Icon name="lock" size={12} />Sensitive: trusted machines only</button>
          </span>
        </span>
      {/if}
      {#if effect}<p class="ax-note" class:bad={!fits.length}>{effect}</p>{/if}
      {#if error}<Failure {error} doing="moving {title}" onretry={send} />{/if}
      <div class="ax-acts">
        <button class="b p" disabled={same || !fits.length || sending} onclick={send}>Move it</button>
        <button class="b" onclick={() => (editing = false)}>Cancel</button>
      </div>
    </div>
  {/if}
{/if}

<style>
  .zones {
    display: grid;
    gap: 8px;
  }
  .zone {
    display: grid;
    gap: 10px;
    padding: var(--s3) var(--s4);
    border-radius: var(--r-md);
    background: var(--bg-page);
    min-width: 0;
  }
  .zone.none {
    background: transparent;
    box-shadow: inset 0 0 0 1px var(--hl);
  }
  .zl {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: var(--t-sm);
  }
  .ms {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(150px, 1fr));
    gap: 6px;
  }
  .m {
    display: grid;
    grid-template-columns: 28px minmax(0, 1fr) auto;
    align-items: center;
    gap: 8px;
    padding: 6px 10px 6px 6px;
    border-radius: var(--r-md);
    background: var(--surface);
    transition: opacity var(--d2) var(--ease);
  }
  .m .mt {
    width: 28px;
    height: 28px;
  }
  .m.here {
    box-shadow: inset 0 0 0 1px var(--ok), 0 0 20px -6px var(--ok);
  }
  .m.out {
    opacity: 0.38;
  }
  .m.down .mn b {
    text-decoration: line-through;
  }
  .mn {
    display: grid;
    min-width: 0;
    font-size: var(--t-cap);
  }
  .mn b {
    font-weight: 600;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .mn small {
    color: var(--mute);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .lock {
    color: var(--mute);
    display: grid;
  }
  .gap {
    margin-top: var(--s3);
  }
</style>
