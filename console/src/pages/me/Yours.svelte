<script lang="ts">
  // What is the person's own: their assistant, the apps they run for
  // themselves and the guide, each as a door with its picture.
  import { mark } from "../../lib/logos";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Section from "../../ds/page/Section.svelte";

  // The assistants people know, so the door says what is behind it.
  const KNOWN = ["claude", "openai", "googlegemini", "mistralai"];
</script>

<Section icon="spark" title="Yours alone" statement="Your own AI, your own apps" caption="They work with your account and your rights, and nobody else sees them.">
  <div class="doors">
    <a href="/assistant"><span class="p">{#each KNOWN as k (k)}<AppIcon title={k} mark={mark([k])} size={32} />{/each}</span><span class="t"><b>Your assistant</b><small>The AI you like works in the cell as you</small></span><Icon name="go" size={14} /></a>
    <a href="/own"><span class="p"><span class="i"><Icon name="apps" size={18} /></span></span><span class="t"><b>Your own apps</b><small>Apps you run just for yourself</small></span><Icon name="go" size={14} /></a>
    <a href="/guide"><span class="p"><span class="i"><Icon name="book" size={18} /></span></span><span class="t"><b>Help and guide</b><small>One short page per task, or just ask</small></span><Icon name="go" size={14} /></a>
  </div>
</Section>

<style>
  .doors {
    display: grid;
    gap: 8px;
    margin-top: var(--s3);
  }
  a {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto auto;
    gap: 14px;
    align-items: center;
    padding: 14px 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: inherit;
    text-decoration: none;
    transition: box-shadow var(--d1) var(--ease);
  }
  a:hover,
  a:focus-visible {
    outline: 0;
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .p {
    grid-column: 2;
    grid-row: 1;
    display: flex;
  }
  .p > :global(* + *) {
    margin-left: -8px;
  }
  .i {
    width: 32px;
    height: 32px;
    display: grid;
    place-items: center;
    border-radius: var(--r-sm);
    background: var(--surface);
  }
  .t {
    display: grid;
    min-width: 0;
  }
  b {
    font-size: var(--t-body);
    font-weight: 600;
  }
  small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
</style>
