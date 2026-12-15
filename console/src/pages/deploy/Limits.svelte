<script lang="ts">
  // What a check for malicious packages looked at, in one row, and one
  // click deeper what it cannot see (E-463): nobody should read a clean
  // check as proof.
  import { clean, UNCHECKED, type Check } from "../../lib/malware";
  import { ago } from "../../lib/time";
  import Sheet from "../../ds/Sheet.svelte";
  import Row from "../../ds/page/Row.svelte";

  // check is undefined while there was none; title replaces the check's own line.
  let { check, title = "" }: { check?: Check; title?: string } = $props();
  const said = $derived(check ? clean(check) : { text: "Not checked for malicious packages yet", tone: "" });
  let open = $state(false);
</script>

<Row icon="shield" title={title || said.text} note={check ? `Checked ${ago(check.at)}` : "Once it runs"}>
  {#snippet trail()}<button class="lk" onclick={() => (open = true)}>What it cannot see ›</button>{/snippet}
</Row>

{#if open}
  <Sheet title="The package check" icon="shield" onclose={() => (open = false)}>
    <p class="says">
      {#if !check}{UNCHECKED}
      {:else if check.index}Compared {ago(check.at)} with the cell's own list of packages reported as malicious, from {ago(check.index)}. No name of what you run left the cell for it.
      {:else}The cell has no copy of the list of malicious packages yet, so nothing was compared. It makes one every night.{/if}
    </p>
    <h3>What it cannot see</h3>
    <Row icon="warn" title="New malicious code" note="Nobody has reported it yet. Without a find, an app is not proven harmless." />
    <Row icon="sec" title="Ordinary security holes" note="They never stop an app, and they are not in this list." />
    <Row icon="apps" title="PHP and system packages in an image" note="The list covers npm, PyPI, RubyGems, crates.io, NuGet, Go and Maven." />
    {#each check?.unread ?? [] as u, i (i)}<Row icon="files" title="{u.what}: not read" note={u.why} />{/each}
  </Sheet>
{/if}

<style>
  button.lk {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    font-size: var(--t-sm);
    cursor: pointer;
    white-space: nowrap;
  }
  .says {
    margin: 0 0 var(--s4);
    color: var(--t2);
    font-size: var(--t-sm);
    line-height: 1.45;
  }
  h3 {
    margin: 0 0 var(--s1);
    font-size: var(--t-micro);
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: var(--tr-c);
    color: var(--mute);
  }
</style>
