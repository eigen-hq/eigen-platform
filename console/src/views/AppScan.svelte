<script lang="ts">
  // Whether the cell checks the files people give this app (E-470), in one
  // line on its page, with the way to what was found in it.
  import { api, must } from "../lib/api/client";
  import { held, MALWARE, scannerSaid, type Quarantine } from "../lib/malware";
  import { ago } from "../lib/time";
  import Icon from "../lib/ui/Icon.svelte";

  let { app }: { app: string } = $props();
  let q = $state<Quarantine | null>(null);
  let failed = $state("");
  $effect(() => {
    api.GET("/v0/quarantine").then(must).then((x) => (q = x), (e: unknown) => (failed = e instanceof Error ? e.message : String(e)));
  });
  const waiting = $derived(held(q?.finds).filter((f) => f.app === app).length);
  const said = $derived(q ? scannerSaid({ ...q.scanner, mail: false }, ago) : null);
</script>

{#if failed}
  <span class="scan">Whether its files are checked for malware is not readable now: {failed}</span>
{:else if said}
  <a class="scan" href={MALWARE}><span class="mark {waiting ? 'warn' : said.tone}" aria-hidden="true"><Icon name="file" size={15} stroke={1.9} /></span><span>{waiting ? `${waiting === 1 ? "One file" : `${waiting} files`} given to it ${waiting === 1 ? "is" : "are"} in quarantine` : said.tone === "ok" ? "Files people give it are checked for malware" : said.title}</span><Icon name="right" size={13} stroke={2} /></a>
{/if}

<style>
  .scan {
    display: flex;
    align-items: center;
    gap: 9px;
    margin-top: 8px;
    font-size: 13.5px;
    color: var(--color-text);
  }
  a.scan:hover {
    color: var(--color-ink);
  }
  .mark {
    display: inline-flex;
    color: var(--color-muted);
  }
  .mark.ok {
    color: var(--color-ok);
  }
  .mark.warn {
    color: var(--color-warn-ink);
  }
</style>
