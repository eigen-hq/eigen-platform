<script lang="ts">
  // What a check for malicious packages looked at, as one tap, and behind it
  // what it cannot see (E-463): nobody should read a clean check as proof.
  import { clean, UNCHECKED, type Check } from "../../lib/malware";
  import { ago } from "../../lib/time";
  import { plural } from "../../lib/text";
  import Icon from "@cell/ui/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Row from "../../ds/page/Row.svelte";

  // check is undefined while there was none; title replaces the check's own line.
  let { check, title = "" }: { check?: Check; title?: string } = $props();
  const said = $derived(check ? clean(check) : { text: "Not checked for malicious packages yet", tone: "" });
  let open = $state(false);
</script>

<button type="button" class="chk" onclick={() => (open = true)}><Icon name="shield" size={16} /><b>{title || (check?.index && !check.found.length && check.packages && !check.unread.length ? `${plural(check.packages, "package")} checked` : said.text)}</b>{#if check}<span>{ago(check.at)}</span>{/if}</button>

{#if open}
  <Sheet title="The package check" icon="shield" onclose={() => (open = false)}>
    <p class="says">
      {#if !check}{UNCHECKED}
      {:else if check.index}Compared {ago(check.at)} with the cell's own list of packages reported as malicious, from {ago(check.index)}. No name of what you run left the cell for it.
      {:else}The cell has no copy of the list of malicious packages yet, so nothing was compared. It makes one every night.{/if}
    </p>
    <h3>What it cannot see</h3>
    <Row icon="warn" title="New malicious code" note="Nobody has reported it yet." />
    <Row icon="sec" title="Ordinary security vulnerabilities" note="They never stop an app." />
    <Row icon="apps" title="PHP and system packages in an image" note="The list covers npm, PyPI, RubyGems, crates.io, NuGet, Go and Maven." />
    {#each check?.unread ?? [] as u, i (i)}<Row icon="files" title="{u.what}: not read" note={u.why} />{/each}
  </Sheet>
{/if}

<style>
  .chk {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    min-height: 32px;
    padding: 0 14px 0 10px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    color: inherit;
    font: inherit;
    font-size: var(--t-cap);
    text-align: left;
    cursor: pointer;
  }
  .chk:hover {
    box-shadow: inset 0 0 0 1px var(--ink);
  }
  .chk b {
    font-weight: 600;
  }
  .chk span {
    color: var(--mute);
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
    color: var(--mute);
  }
</style>
