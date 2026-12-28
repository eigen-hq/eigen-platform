<script lang="ts">
  // The login of another mail server: the platform signs in there first, and only
  // then does anything change.
  import { Input } from "$lib/components/ui/input";
  import type { components } from "$lib/api/schema";
  import { carry, send } from "$lib/api/write";
  import Fact from "../../parts/Fact.svelte";
  import Flip from "../../parts/Flip.svelte";
  import { ask } from "../../shell/asked.svelte";

  let host = $state(""), port = $state(""), user = $state(""), password = $state(""), from = $state(""), tls = $state(false), had = $state("");
  const mail = (s: string) => /^[^@\s]+@[^@\s]+$/.test(s.trim());
  /** The password there is counts for the login it came with. */
  const keeps = $derived(!!had && had === `${user.trim()} ${host.trim()}`);
  const ready = () => !!host.trim() && mail(from) && (!port.trim() || (Number(port) > 0 && Number(port) < 65536)) && (!user.trim() || !!password || keeps);

  export function begin(at: HTMLElement, now?: components["schemas"]["Mail"]) {
    const there = now && !now.own && now.configured ? now : undefined;
    [host, port, user, password, from, tls] = [there?.host ?? "", there?.port ? String(there.port) : "", there?.username ?? "", "", there?.from ?? "", there?.tls ?? false];
    had = user ? `${user} ${host}` : "";
    ask(at, {
      title: "Send through another server",
      text: "The platform signs in there first. Only when that works does mail go out through it. Your mailboxes stay as they are.",
      yes: "Try it and send there",
      fields,
      ready,
      does: async () => {
        await carry(() => send("put", "/v0/mail", { body: { host: host.trim(), port: port.trim() ? Number(port) : undefined, username: user.trim() || undefined, password: password || undefined, from: from.trim(), tls } }));
        password = "";
      },
    });
  }
</script>

{#snippet fields()}
  <Fact label="Server">{#snippet control()}<Input aria-label="Server" placeholder="smtp.example.com" bind:value={host} maxlength={253} autocomplete="off" autocapitalize="none" spellcheck={false} class="pointer-coarse:h-9" />{/snippet}</Fact>
  <Fact label="Login">{#snippet control()}<Input aria-label="Login" placeholder="Often the mail address" bind:value={user} maxlength={254} autocomplete="off" autocapitalize="none" spellcheck={false} class="pointer-coarse:h-9" />{/snippet}</Fact>
  <Fact label="Password">{#snippet control()}<Input type="password" aria-label="Password" placeholder={keeps ? "Stays as it is" : ""} bind:value={password} autocomplete="off" class="pointer-coarse:h-9" />{/snippet}</Fact>
  <Fact label="Sender">{#snippet control()}<Input type="email" aria-label="Sender" placeholder="it@example.com" bind:value={from} maxlength={254} autocomplete="off" class="pointer-coarse:h-9" />{/snippet}</Fact>
  <Fact label="Port">{#snippet control()}<Input aria-label="Port" inputmode="numeric" placeholder={tls ? "465" : "587"} bind:value={() => port, (v) => ((port = v), (tls = v.trim() === "465" || (v.trim() !== "587" && tls)))} maxlength={5} autocomplete="off" class="pointer-coarse:h-9" />{/snippet}</Fact>
  <Fact label="Encrypted from the start">{#snippet control()}<Flip label="Encrypted from the start" on={tls} onflip={(on) => void (tls = on)} />{/snippet}</Fact>
{/snippet}
