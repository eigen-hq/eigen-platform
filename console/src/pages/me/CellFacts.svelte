<script lang="ts">
  // About the cell the person works in: its clock, who runs the machines,
  // who from outside is in right now, and that everything can move. Each
  // leads to where it is changed.
  import type { components } from "../../lib/api/schema";
  import { clock24 } from "../../lib/time";
  import { clockIn } from "../../lib/zone";
  import Icon from "../../ds/Icon.svelte";
  import type { IconName } from "../../ds/icons";
  import Section from "../../ds/page/Section.svelte";
  import Clock from "../../ds/viz/Clock.svelte";

  type S = components["schemas"];
  let { company, domain, zone, host, support, admin, oversees, onsupport }: { company?: string; /** The cell's domain. */ domain: string; zone?: string; host?: S["Hosting"]["plan"]; support?: S["SupportAccount"][]; admin: boolean; oversees: boolean; onsupport: () => void } = $props();

  const inside = $derived((support ?? []).filter((a) => a.open));
  let now = $state(Date.now());
  $effect(() => {
    const t = setInterval(() => (now = Date.now()), 1000);
    return () => clearInterval(t);
  });
  type Fact = { icon?: IconName; what: string; is: string; href?: string; out?: boolean; open?: () => void; warn?: boolean };
  const facts = $derived<Fact[]>([
    ...(zone ? [{ what: zone.replace(/_/g, " "), is: clockIn(zone, new Date(now)), href: oversees ? "/updates" : undefined }] : []),
    { icon: "server", what: "Runs the machines", is: host ? host.name : "You", href: host ? (admin ? host.url : undefined) : "/machines", out: !!host },
    ...(support ? [{ icon: "eye" as const, what: inside.length ? `In until ${clock24(inside[0]!.until ?? "")}` : "In from outside", is: inside.length ? inside.map((a) => a.name || a.username).join(", ") : "Nobody", open: onsupport, warn: inside.length > 0 }] : []),
    { icon: "out", what: "Can move out", is: "Everything", href: "/backups" },
  ]);
</script>

<Section icon="home" title="The cell you work in" wide statement={company ? `${company}'s cell` : domain} caption={company ? domain : ""}>
  {#snippet link()}{#if oversees}<a class="lk" href="/access">Who may do what ›</a>{/if}{/snippet}
  <div class="facts">
    {#each facts as f (f.what)}
      {#snippet body()}<span class="i" class:warn={f.warn}>{#if f.icon}<Icon name={f.icon} size={24} />{:else}<Clock {now} {zone} />{/if}</span><b>{f.is}</b><small>{f.what}</small>{/snippet}
      {#if f.open}<button type="button" onclick={f.open}>{@render body()}</button>
      {:else if f.href}<a href={f.href} target={f.out ? "_blank" : undefined} rel={f.out ? "noopener" : undefined}>{@render body()}</a>
      {:else}<div>{@render body()}</div>{/if}
    {/each}
  </div>
</Section>

<style>
  .facts {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(170px, 50% - 4px), 1fr));
    gap: 8px;
    margin-top: var(--s4);
  }
  .facts > * {
    display: grid;
    align-content: start;
    gap: 2px;
    padding: 18px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: inherit;
    text-align: left;
    text-decoration: none;
    transition: box-shadow var(--d1) var(--ease);
  }
  .facts > :is(a, button):is(:hover, :focus-visible) {
    outline: 0;
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .i {
    width: 48px;
    height: 48px;
    display: grid;
    place-items: center;
    margin-bottom: 14px;
    border-radius: 50%;
    background: var(--surface);
  }
  .i.warn {
    background: var(--warn);
    color: #000;
  }
  small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  b {
    font-size: var(--t-lead);
    font-weight: 600;
    line-height: 1.25;
    overflow-wrap: anywhere;
  }
</style>
