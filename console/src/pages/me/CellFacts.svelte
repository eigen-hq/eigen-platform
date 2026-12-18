<script lang="ts">
  // About the cell the person works in: whose it is, its clock, who runs it,
  // who from outside is in right now, and that everything can move. Each
  // leads to where it is changed.
  import type { components } from "../../lib/api/schema";
  import { clock24 } from "../../lib/time";
  import Icon from "../../ds/Icon.svelte";
  import type { IconName } from "../../ds/icons";
  import Section from "../../ds/page/Section.svelte";

  type S = components["schemas"];
  let { company, domain, zone, host, support, admin, oversees, onsupport }: { company?: string; /** The cell's domain. */ domain: string; zone?: string; host?: S["Hosting"]["plan"]; support?: S["SupportAccount"][]; admin: boolean; oversees: boolean; onsupport: () => void } = $props();

  const inside = $derived((support ?? []).filter((a) => a.open));
  // The time there now, as the cell writes it.
  const there = $derived(zone ? new Date().toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit", timeZone: zone }) : "");
  type Fact = { icon: IconName; what: string; is: string; note: string; href?: string; out?: boolean; open?: () => void; warn?: boolean };
  const facts = $derived<Fact[]>([
    ...(zone ? [{ icon: "moon" as const, what: "Its clock", is: zone.replace(/_/g, " "), note: `${there} there now. Nights, quiet hours and budgets go by it.`, href: oversees ? "/updates" : undefined }] : []),
    { icon: "server", what: "Who runs the machines", is: host ? host.name : "You do", note: host ? (admin ? "Your plan and your bills are there." : "They host this cell.") : "On machines of your own.", href: host ? (admin ? host.url : undefined) : "/machines", out: !!host },
    ...(support ? [{ icon: "eye" as const, what: "Who from outside is in", is: inside.length ? inside.map((a) => a.name || a.username).join(", ") : "Nobody", note: inside.length ? `Until ${clock24(inside[0]!.until ?? "")}, then locked again by itself.` : "Support gets in only when you let them, for a while.", open: onsupport, warn: inside.length > 0 }] : []),
    { icon: "out", what: "Moving in and out", is: "Everything can move", note: "Apps, data and people, to another cell or to files of your own.", href: "/backups" },
  ]);
</script>

<Section icon="home" title="The cell you work in" wide statement={company ? `${company}'s cell` : domain} caption={company ? domain : "Your company's own place for its software."}>
  {#snippet link()}{#if oversees}<a class="lk" href="/access">Who may do what ›</a>{/if}{/snippet}
  <div class="facts">
    {#each facts as f (f.what)}
      {#snippet body()}<span class="i" class:warn={f.warn}><Icon name={f.icon} size={18} /></span><small>{f.what}</small><b>{f.is}</b><em>{f.note}</em>{/snippet}
      {#if f.open}<button type="button" onclick={f.open}>{@render body()}</button>
      {:else if f.href}<a href={f.href} target={f.out ? "_blank" : undefined} rel={f.out ? "noopener" : undefined}>{@render body()}</a>
      {:else}<div>{@render body()}</div>{/if}
    {/each}
  </div>
</Section>

<style>
  .facts {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
    gap: 8px;
    margin-top: var(--s4);
  }
  .facts > * {
    display: grid;
    align-content: start;
    gap: 2px;
    padding: 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: inherit;
    text-align: left;
    text-decoration: none;
    transition: box-shadow var(--d1) var(--ease);
  }
  .facts > :is(a, button):hover,
  .facts > :is(a, button):focus-visible {
    outline: 0;
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .i {
    width: 36px;
    height: 36px;
    display: grid;
    place-items: center;
    margin-bottom: 10px;
    border-radius: 50%;
    background: var(--surface);
  }
  .i.warn {
    background: var(--warn);
    color: #000;
  }
  small,
  em {
    font-size: var(--t-cap);
    font-style: normal;
    color: var(--mute);
    line-height: 1.35;
  }
  b {
    font-size: var(--t-body);
    font-weight: 600;
    overflow-wrap: anywhere;
  }
</style>
