<script lang="ts">
  // Whether the cell checks the files people give this app (E-470), as one
  // row of its Safety section, with the way to what was found in it.
  import { api, must } from "../../../lib/api/client";
  import { held, MALWARE, scannerSaid, type Quarantine } from "../../../lib/malware";
  import { ago } from "../../../lib/time";
  import Failure from "../../../lib/ui/Failure.svelte";
  import Row from "../../../ds/page/Row.svelte";

  let { app }: { app: string } = $props();
  let q = $state<Quarantine | null>(null);
  let failed = $state<unknown>("");
  let tries = $state(0);
  $effect(() => {
    void tries;
    failed = "";
    api.GET("/v0/quarantine").then(must).then((x) => (q = x), (e: unknown) => (failed = e));
  });
  const waiting = $derived(held(q?.finds).filter((f) => f.app === app).length);
  const said = $derived(q ? scannerSaid({ ...q.scanner, mail: false }, ago) : null);
</script>

{#if failed}
  <Failure error={failed} doing="reading whether its files are checked for malware" onretry={() => tries++} />
{:else if said}
  <Row
    icon="files"
    title={waiting ? `${waiting === 1 ? "One file" : `${waiting} files`} given to it ${waiting === 1 ? "is" : "are"} in quarantine` : said.tone === "ok" ? "Files people give it are checked for malware" : said.title}
    note={waiting ? "Held until someone decides" : "Each file, before it reaches the app"}
    href={MALWARE}
  />
{/if}
