<script lang="ts">
  // Whether the cell checks the files people give this app (E-470), as one
  // of its layers of protection, with the way to what was found in them.
  import { api, must } from "../../../lib/api/client";
  import { held, MALWARE, scannerSaid, type Quarantine } from "../../../lib/malware";
  import { ago } from "../../../lib/time";
  import Failure from "../../../lib/ui/Failure.svelte";
  import Icon from "../../../ds/Icon.svelte";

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
  {@const ok = said.tone === "ok"}
  <a class="ax-ly" class:bad={waiting > 0} class:warn={!waiting && !ok} href={MALWARE} title={ok ? "Each file is checked for malware before it reaches the app" : `${said.title}. ${said.text}`}>
    <i><Icon name="files" size={18} /><Icon name="arrow" size={12} /><Icon name={ok ? "shield" : "warn"} size={18} /></i><b>Files</b><small>{waiting ? `${waiting} held back` : ok ? "each one checked" : "not checked"}</small>
  </a>
{/if}
