<script lang="ts">
  // How mail leaves here: through the platform's own mail server, or through one of a
  // provider, whose login is tried before it counts.
  import SendIcon from "phosphor-svelte/lib/PaperPlaneTiltIcon";
  import { read } from "$lib/api/read.svelte";
  import { carry, send } from "$lib/api/write";
  import { admin } from "$lib/rights";
  import Fact from "../../parts/Fact.svelte";
  import Go from "../../parts/Go.svelte";
  import Notice from "../../parts/Notice.svelte";
  import Panel from "../../parts/Panel.svelte";
  import { ask } from "../../shell/asked.svelte";
  import Relay from "./Relay.svelte";

  const me = read("/v0/whoami"), mail = read("/v0/mail");
  let relay = $state<Relay>();
  const own = (at: HTMLElement) =>
    ask(at, {
      title: "Send through your own mail server?",
      text: "The platform first tries whether other mail servers take mail from here. Some hosts block that until you ask them.",
      yes: "Try it and send from here",
      does: () => carry(() => send("put", "/v0/mail", { body: { own: true } })),
    });
</script>

<Relay bind:this={relay} />
<Panel title="How mail goes out">
  {#snippet mark()}<SendIcon class="size-5" />{/snippet}
  {#if mail.value}
    {@const m = mail.value}
    {#if !m.configured}
      <Notice title="No mail goes out yet" text="Invitations and warnings do not reach anybody until it does." />
    {/if}
    <Fact label="Through" text={!m.configured ? "Nothing yet" : m.own ? "Your own mail server" : m.host} />
    <Fact label="Sender" text={m.from} />
    {#if m.configured && !m.own}
      <Fact label="Login" text={m.username || "None"} />
      <Fact label="Port" text={m.port ? String(m.port) : undefined} />
      <Fact label="Encrypted" text={m.tls ? "From the start" : "Once connected"} />
    {/if}
    {#if admin(me.value)}
      <div class="flex flex-wrap gap-2 px-1 py-2">
        {#if m.ownServer && !m.own}<Go does={own}>Send through your own server</Go>{/if}
        <Go variant="outline" does={(at) => relay?.begin(at, m)}>{m.configured && !m.own ? "Change the login" : "Send through another server"}</Go>
      </div>
    {/if}
  {/if}
</Panel>
