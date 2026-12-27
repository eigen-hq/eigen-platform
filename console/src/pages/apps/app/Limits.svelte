<script lang="ts">
  // What a check for malicious packages looked at and, one click deeper,
  // what it cannot see (E-463): nobody should read a clean check as proof.
  import { clean, UNCHECKED, type Check } from "../../../lib/malware";
  import { ago } from "../../../lib/time";
  import Row from "../../../ds/page/Row.svelte";

  // check is undefined while there was none. line: the summary in place of
  // the check's own, such as beside its finds.
  // bare: only the way to what it cannot see, under a picture of the check.
  let { check, line = "", bare = false }: { check?: Check; line?: string; bare?: boolean } = $props();
  const said = $derived(check ? clean(check) : { text: "Not checked for malicious packages yet", tone: "" });
  let open = $state(false);
</script>

{#if bare}<button class="lk bare" aria-expanded={open} onclick={() => (open = !open)}>{open ? "Less" : "What it cannot see"} ›</button>
{:else}<Row icon="shield" title={line || said.text} note={check ? `Compared ${ago(check.at)}` : "Within minutes after it starts"}>
  {#snippet trail()}<button class="lk" aria-expanded={open} onclick={() => (open = !open)}>{open ? "Less" : "What it cannot see"}</button>{/snippet}
</Row>{/if}
{#if open}
  <div class="ax-open lim" class:bare>
    {#if !check}
      <p class="ax-note">{UNCHECKED}</p>
    {:else if check.index}
      <p class="ax-note">Compared with the cell's own list of packages reported as malicious, from {ago(check.index)}. No name of what you run left the cell for it.</p>
    {:else}
      <p class="ax-note">The cell has no copy of the list of malicious packages yet, so nothing was compared. It makes one every night.</p>
    {/if}
    <ul>
      <li>New malicious code that nobody has reported yet. Without a find, an app is not proven harmless.</li>
      <li>Ordinary security vulnerabilities. They never stop an app, and they are not in this list.</li>
      <li>Packages of PHP and of the Linux system inside an image. The list covers npm, PyPI, RubyGems, crates.io, NuGet, Go and Maven.</li>
      {#each check?.unread ?? [] as u, i (i)}<li><span class="ax-mono">{u.what}</span>: not read. {u.why}</li>{/each}
    </ul>
  </div>
{/if}

<style>
  .lim {
    padding-bottom: var(--s3);
  }
  .lim.bare {
    padding-left: 0;
  }
  button.bare {
    margin-top: 12px;
    font-size: var(--t-sm);
  }
  .lim ul {
    margin: var(--s2) 0 0;
    padding-left: 18px;
    font-size: var(--t-sm);
    color: var(--mute);
    line-height: 1.45;
  }
  .lim li + li {
    margin-top: 4px;
  }
</style>
