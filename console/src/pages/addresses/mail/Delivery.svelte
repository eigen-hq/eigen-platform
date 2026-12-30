<script lang="ts">
  // What other mail servers check, as stations on the mail's way out and
  // in. The one picked says what it found and offers the fix.
  import type { components } from "../../../lib/api/schema";
  import { delivery } from "../../../lib/mailview";
  import { ago } from "../../../lib/time";
  import { ask } from "../../../shell/ask.svelte";
  import { provider } from "../../../shell/provider.svelte";
  import type { StepName } from "../../../lib/elsewhere";
  import type { IconName } from "@cell/ui/icons";
  import Section from "../../../ds/page/Section.svelte";
  import Tech from "../../../ds/page/Tech.svelte";
  import MailWay from "../../../ds/viz/MailWay.svelte";

  let { server, onrecords }: { server: components["schemas"]["MailServer"]; onrecords: () => void } = $props();

  const del = $derived(delivery(server));
  const ports = $derived((server.health?.ports?.ports ?? []).filter((p) => p.state !== "open"));
  const STOP: Record<string, { label: string; icon: IconName; inn?: boolean }> = {
    lists: { label: "Blocklists", icon: "shield" },
    name: { label: "Name", icon: "server" },
    trust: { label: "Signature", icon: "key" },
    mx: { label: "Address", icon: "mail", inn: true },
    sts: { label: "Policy", icon: "book", inn: true },
    cert: { label: "Encryption", icon: "lock", inn: true },
  };
  const kind = (key: string) => (key.startsWith("list-") ? "lists" : key);
  /** What somebody does at their host or where the domain is kept. */
  const DO: Record<string, StepName> = { name: "reverse-dns", trust: "mail-records", mx: "mail-records" };
  const todo = (key: string): StepName | undefined => (key.startsWith("port-") ? "ports" : DO[key]);
  const ORDER = Object.keys(STOP);
  const checks = $derived([
    ...del.rows.map((r) => ({ ...r, links: r.links ?? [], ...(STOP[kind(r.key)] ?? { label: r.title, icon: "info" as const }) })).sort((x, y) => ORDER.indexOf(kind(x.key)) - ORDER.indexOf(kind(y.key))),
    ...ports.map((p) => ({ key: `port-${p.port}`, title: `Port ${p.port} is closed from outside`, note: p.for, tone: "warn" as const, links: [{ href: "/addresses", label: "Addresses" }], label: `Port ${p.port}`, icon: "net" as const, inn: true })),
  ]);
  const lane = (inn: boolean) => checks.filter((c) => !!c.inn === inn);
  let station = $state<string>();
  const at = $derived(checks.find((c) => c.key === station) ?? [...lane(false), ...lane(true)].find((c) => c.tone === "warn"));
</script>

<Section icon="net" title="Delivery" wide statement={del.tone === "ok" ? "Receivers trust your mail" : del.statement} need={del.tone === "warn"}>
  {#snippet link()}<span class="lks"><span class="cap2">{server.health ? ago(server.health.checked) : "not checked yet"}</span><button class="lk" onclick={onrecords}>Records ›</button></span>{/snippet}
  <MailWay out={lane(false)} inn={lane(true)} bind:selected={() => at?.key, (v) => (station = v)} />
  {#if at}
    {#key at.key}
      <div class="at">
        <b>{at.title}</b>
        {#if at.tone !== "ok"}<p>{at.note}</p>{/if}
        {#if at.tone === "warn" || at.links.length}
          <span class="acts">{#if at.tone === "warn" && todo(at.key)}<button class="b p" onclick={() => (provider.open(todo(at.key)!), (station = ""))}>Show me how</button>{:else if at.tone === "warn" && ask.can}<button class="b p" onclick={() => ask.open(`${at.title}. Fix this with me: `, "Mail, Delivery")}>Fix with me</button>{/if}{#each at.links as l}<a class="b" href={l.href} target={l.href.startsWith("/") ? undefined : "_blank"} rel="noreferrer">{l.label} ›</a>{/each}</span>
        {/if}
      </div>
    {/key}
  {/if}
  <Tech cells={[...del.rows.map((r): [string, string] => [r.title, r.tone === "ok" ? "fine" : r.tone === "warn" ? "needs a look" : "not checked"]), ...(server.health?.blocklists ?? []).map((l): [string, string] => [l.list, l.state === "clear" ? "not listed" : l.state === "listed" ? "listed" : "unknown"])]} />
</Section>

<style>
  .lks {
    display: flex;
    align-items: baseline;
    gap: 16px;
  }
  .at {
    display: grid;
    gap: 6px;
    padding: var(--s4);
    border-radius: var(--r-lg);
    background: var(--bg-page);
    animation: rise 0.3s var(--ease) both;
  }
  .at p {
    margin: 0;
    max-width: 70ch;
    font-size: var(--t-sm);
    color: var(--t2);
    overflow-wrap: anywhere;
  }
  .acts {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin-top: 4px;
  }
  .at .b:not(.p) {
    background: var(--surface);
    color: inherit;
    text-decoration: none;
  }
  @media (prefers-reduced-motion: reduce) {
    .at {
      animation: none;
    }
  }
</style>
