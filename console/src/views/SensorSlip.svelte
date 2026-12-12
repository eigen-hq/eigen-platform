<script lang="ts">
  // An alert of the sensor Ops could not judge (E-517), as one row of what
  // waits for the admin: the app still runs, and they decide whether it may.
  import type { components } from "../lib/api/schema";
  import { MALWARE } from "../lib/malware";
  import { itemPath } from "../lib/route";
  import { headline, type Alert } from "../lib/sensor";
  import Icon from "../lib/ui/Icon.svelte";
  import Logo from "../lib/ui/Logo.svelte";

  let { alert: a, app }: { alert: Alert; app?: components["schemas"]["App"] } = $props();
</script>

<a class="slip row" href={itemPath(MALWARE, a.name)}>
  <Logo app={app ?? { name: a.app }} title={a.title} size={36} />
  <span class="txt">
    <strong>{headline(a)}</strong>
    <small>Ops could not tell whether that is part of its work. It still runs: cut it off, or say it is harmless.</small>
  </span>
  <span class="go">Decide<Icon name="right" size={13} stroke={2} /></span>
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
    overflow-wrap: anywhere;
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
