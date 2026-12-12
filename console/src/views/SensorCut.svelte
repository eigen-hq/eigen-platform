<script lang="ts">
  // An app the sensor cut off for what it did while it ran (E-516), on its
  // page: what it did, what the platform did, what Ops makes of it, and the
  // way to the decision, which the alert holds.
  import type { Change } from "../lib/change";
  import { MALWARE } from "../lib/malware";
  import { itemPath } from "../lib/route";
  import { verdictLine, type Alert } from "../lib/sensor";
  import { ago } from "../lib/time";
  import Button from "../lib/ui/Button.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import GuideHelp from "./GuideHelp.svelte";

  let { alert: a, title, cut, returning = false, backups = false }: { alert: Alert; title: string; cut?: Change; returning?: boolean; backups?: boolean } = $props();
  const backed = $derived(!!cut?.backup && cut.backup !== "none");
</script>

<section class="cut" aria-labelledby="sensor-h">
  <div class="fh">
    <span class="badge" aria-hidden="true"><Icon name="shield" size={19} stroke={2} /></span>
    <div>
      <h2 id="sensor-h">It {a.text.short}</h2>
      <p>
        {#if returning}It is on its way back to the network.
        {:else}The sensor saw it {ago(a.lastAt)}, and the platform cut {title} off at once: nobody opens it, and it reaches nothing outside its own database and files. Its data is untouched{backed ? ", and a backup was taken right after the cut" : ""}.{/if}
      </p>
    </div>
  </div>
  <div class="ops">
    <Icon name="agents" size={15} stroke={2} />
    <p><strong>{verdictLine(a)}.</strong>{a.reason ? ` ${a.reason}` : ""}</p>
  </div>
  <div class="act">
    <Button href={itemPath(MALWARE, a.name)}>See what it did and decide<Icon name="right" size={13} stroke={2} /></Button>
    {#if backups}<Button kind="plain" href="#h-backups"><Icon name="restore" size={14} stroke={2} />Restore a backup</Button>{/if}
  </div>
  <div class="help"><GuideHelp slug="sensor" label="What to do, step by step" /></div>
</section>

<style>
  .cut {
    display: grid;
    gap: 18px;
    margin-top: 24px;
    padding: 24px 26px;
    border-radius: var(--radius-panel);
    border: 1px solid var(--color-warn-edge);
    background: var(--color-surface);
    box-shadow: var(--shadow-raised);
  }
  .fh {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
    gap: 14px;
  }
  .fh > div {
    flex: 1 1 300px;
    min-width: 0;
  }
  .badge {
    display: grid;
    place-items: center;
    flex: none;
    width: 38px;
    height: 38px;
    border-radius: 12px;
    background: var(--color-warn-bg);
    color: var(--color-warn-ink);
  }
  h2,
  p {
    margin: 0;
  }
  h2 {
    font-size: 22px;
    font-weight: 600;
    letter-spacing: -0.02em;
    color: var(--color-ink);
    text-wrap: balance;
  }
  p {
    max-width: 72ch;
    font-size: 14px;
    color: var(--color-text);
    overflow-wrap: anywhere;
  }
  .fh p {
    margin-top: 4px;
  }
  .ops {
    display: flex;
    gap: 10px;
    padding: 14px 16px;
    border-radius: var(--radius-box);
    background: var(--color-surface-2);
    color: var(--color-agent, var(--color-muted));
  }
  .ops > :global(svg) {
    flex: none;
    margin-top: 3px;
  }
  .ops strong {
    font-weight: 500;
    color: var(--color-ink);
  }
  .act {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
</style>
