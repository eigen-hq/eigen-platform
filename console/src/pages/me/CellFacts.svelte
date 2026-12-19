<script lang="ts">
  // About the cell the person works in: its clock, who runs the machines,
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
  // The time there now, as the cell writes it, and as the hands of a clock.
  const there = $derived(zone ? new Date().toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit", timeZone: zone }) : "");
  const hands = $derived.by(() => {
    const [h, m] = there.split(":").map(Number);
    return { h: ((h! % 12) + m! / 60) * 30, m: m! * 6 };
  });
  type Fact = { icon?: IconName; what: string; is: string; href?: string; out?: boolean; open?: () => void; warn?: boolean };
  const facts = $derived<Fact[]>([
    ...(zone ? [{ what: zone.replace(/_/g, " "), is: there, href: oversees ? "/updates" : undefined }] : []),
    { icon: "server", what: "Runs the machines", is: host ? host.name : "You", href: host ? (admin ? host.url : undefined) : "/machines", out: !!host },
    ...(support ? [{ icon: "eye" as const, what: inside.length ? `In until ${clock24(inside[0]!.until ?? "")}` : "In from outside", is: inside.length ? inside.map((a) => a.name || a.username).join(", ") : "Nobody", open: onsupport, warn: inside.length > 0 }] : []),
    { icon: "out", what: "Can move out", is: "Everything", href: "/backups" },
  ]);
</script>

<Section icon="home" title="The cell you work in" wide statement={company ? `${company}'s cell` : domain} caption={company ? domain : ""}>
  {#snippet link()}{#if oversees}<a class="lk" href="/access">Who may do what ›</a>{/if}{/snippet}
  <div class="facts">
    {#each facts as f (f.what)}
      {#snippet body()}<span class="i" class:warn={f.warn}>{#if f.icon}<Icon name={f.icon} size={24} />{:else}<svg viewBox="0 0 40 40" aria-hidden="true"><circle cx="20" cy="20" r="17" /><path d="M20 20V11" style:rotate="{hands.h}deg" /><path d="M20 20V7" style:rotate="{hands.m}deg" /></svg>{/if}</span><b>{f.is}</b><small>{f.what}</small>{/snippet}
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
  svg {
    width: 48px;
    height: 48px;
    fill: none;
    stroke: var(--ink);
    stroke-width: 2;
    stroke-linecap: round;
  }
  circle {
    stroke: color-mix(in oklch, var(--ink) 18%, transparent);
  }
  path {
    transform-origin: 20px 20px;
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
