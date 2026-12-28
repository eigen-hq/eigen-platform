<script lang="ts">
  // Where someone is signed in now.
  import DeviceIcon from "phosphor-svelte/lib/DevicesIcon";
  import type { components } from "$lib/api/schema";
  import { read } from "$lib/api/read.svelte";
  import { send } from "$lib/api/write";
  import { appTitle, type User } from "$lib/say";
  import { when } from "$lib/words";
  import Line from "../../parts/Line.svelte";
  import Part from "../../parts/Part.svelte";
  type Session = components["schemas"]["Session"];
  let { u }: { u: User } = $props();
  const apps = read("/v0/apps");
  let all = $state.raw<Session[]>();
  let failed = $state(false);
  // Anew with the person, who is read anew after everything that is done here.
  $effect(() => {
    let wanted = true;
    send("get", "/v0/users/{name}/sessions", { at: { name: u.username } }).then(
      (s) => wanted && ([all, failed] = [s, false]),
      () => wanted && (failed = true),
    );
    return () => (wanted = false);
  });
  const where = (s: Session) => [s.browser, s.system].filter(Boolean).join(" on ") || s.apps.map((a) => appTitle(apps.value, a)).join(", ") || "Somewhere";
</script>

{#if all?.length}
  <Part title="Signed in now" count={all.length}>
    {#each all as s, i (i)}<Line text={where(s)} more={when(s.lastSeen)}>{#snippet mark()}<DeviceIcon class="size-5" />{/snippet}</Line>{/each}
  </Part>
{:else if failed}
  <Part title="Signed in now"><p class="px-1 py-1.5 text-muted-foreground">That did not load just now.</p></Part>
{/if}
