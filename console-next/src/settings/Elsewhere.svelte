<script lang="ts">
  // Signs one out on every other device, in the profile's last row.
  import OutIcon from "phosphor-svelte/lib/SignOutIcon";
  import { read } from "$lib/api/read.svelte";
  import { carry, send } from "$lib/api/write";
  import { many } from "$lib/words";
  import { ask } from "../shell/asked.svelte";
  import Does from "./Does.svelte";
  const sessions = read("/v0/me/sessions");
  const others = $derived(sessions.value?.filter((s) => !s.here).length ?? 0);
</script>

{#if others}
  <Does
    label="Sign out everywhere else"
    icon={OutIcon}
    does={(at) =>
      ask(at, {
        title: `Sign out on ${many(others, "other device")}?`,
        text: "You stay signed in here. If somebody else was in, change your password too.",
        yes: "Sign out",
        does: () => carry(() => send("delete", "/v0/me/sessions")),
      })}
  />
{/if}
