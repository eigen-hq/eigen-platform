<script lang="ts">
  // What is the person's own: their assistant, the apps they run for
  // themselves, their computers once devices are switched on (E-623; who
  // oversees all has the Devices page) and the guide, each as a door with
  // its picture.
  import { api } from "../../lib/api/client";
  import { mark } from "../../lib/logos";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Section from "../../ds/page/Section.svelte";

  let { role }: { role: string } = $props();
  let devices = $state(false);
  $effect(() => {
    // A door that cannot be read stays away: the page behind it says why.
    if (role !== "admin" && role !== "auditor") api.GET("/v0/me/devices").then((r) => (devices = !!r.data?.enabled || !!r.data?.devices.length), () => {});
  });

  // The assistants people know, so the door says what is behind it.
  const KNOWN = ["claude", "openai", "googlegemini", "mistralai"];
</script>

<Section icon="spark" title="Yours alone" statement="Only you see these">
  <div class="doors" class:more={devices}>
    <a href="/assistant"><span class="p four">{#each KNOWN as k (k)}<AppIcon title={k} mark={mark([k])} size={30} />{/each}</span><b>Your assistant</b></a>
    <a href="/own"><span class="p"><Icon name="apps" size={34} /></span><b>Your own apps</b></a>
    {#if devices}<a href="/devices"><span class="p"><Icon name="desktop" size={34} /></span><b>Your computers</b></a>{/if}
    <a href="/guide"><span class="p"><Icon name="book" size={34} /></span><b>Help and guide</b></a>
  </div>
</Section>

<style>
  .doors {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 8px;
    margin-top: var(--s4);
  }
  .more {
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 130px), 1fr));
  }
  a {
    display: grid;
    gap: 14px;
    justify-items: center;
    padding: 24px 8px 18px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: inherit;
    text-align: center;
    text-decoration: none;
    transition: box-shadow var(--d1) var(--ease);
  }
  a:is(:hover, :focus-visible) {
    outline: 0;
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .p {
    display: grid;
    place-items: center;
    height: 66px;
    transition: translate var(--d2) var(--ease);
  }
  a:hover .p {
    translate: 0 -3px;
  }
  .four {
    grid-template-columns: 30px 30px;
    gap: 6px;
  }
  b {
    font-size: var(--t-sm);
    font-weight: 600;
  }
</style>
