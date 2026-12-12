<script lang="ts">
  // An app cut off from the network for a malicious package (E-463), or for
  // what the sensor saw it do (E-516), as one row of what waits for the
  // admin: its page says what to change and how it comes back.
  import type { components } from "../lib/api/schema";
  import { itemPath } from "../lib/route";
  import { verdictLine, type Alert } from "../lib/sensor";
  import Icon from "../lib/ui/Icon.svelte";
  import Logo from "../lib/ui/Logo.svelte";

  let { app, title, alert }: { app: components["schemas"]["App"]; title: string; alert?: Alert } = $props();
</script>

<a class="slip row" href={itemPath("/apps", app.name)}>
  <Logo {app} {title} size={36} />
  <span class="txt">
    <strong>{title} is cut off from the network</strong>
    {#if alert}<small>It {alert.text.short}. {verdictLine(alert)}. See what it did, and decide how it comes back.</small>
    {:else}<small>It brought a package known as malicious. See which passwords and keys to change, and how it comes back.</small>{/if}
  </span>
  <span class="go">See what to do<Icon name="right" size={13} stroke={2} /></span>
</a>

<style>
  .slip {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-items: center;
    gap: 16px;
    padding: 18px 22px;
  }
  strong,
  small {
    display: block;
  }
  strong {
    font-size: 15px;
    font-weight: 500;
    color: var(--color-ink);
  }
  small {
    margin-top: 2px;
    font-size: 13px;
    color: var(--color-text);
  }
  @media (max-width: 640px) {
    .slip {
      grid-template-columns: auto minmax(0, 1fr);
    }
    .go {
      grid-column: 2;
    }
  }
</style>
