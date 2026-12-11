<script lang="ts">
  // Own changes to an app that do not fit its project's new version (E-497),
  // as one row of what waits: its page has what collides and the task.
  import type { components } from "../lib/api/schema";
  import { itemPath } from "../lib/route";
  import Icon from "../lib/ui/Icon.svelte";
  import Logo from "../lib/ui/Logo.svelte";

  let { app, title }: { app: components["schemas"]["App"]; title: string } = $props();
</script>

<a class="slip row" href="{itemPath("/apps", app.name)}#changes">
  <Logo {app} {title} size={36} />
  <span class="txt">
    <strong>Your changes to {title} need a look</strong>
    <small>{app.adapted?.line}{app.adapted?.keeper ? ` ${app.adapted.keeper} looks after them.` : ""}</small>
  </span>
  <span class="go">{app.adapted?.state === "unrelated" ? "Name the version" : "See the task"}<Icon name="right" size={13} stroke={2} /></span>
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
