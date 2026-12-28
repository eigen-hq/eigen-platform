<script lang="ts">
  // A new address: one person's own, or one that several read.
  import AddIcon from "phosphor-svelte/lib/PlusIcon";
  import { Input } from "$lib/components/ui/input";
  import { read } from "$lib/api/read.svelte";
  import { carry, send } from "$lib/api/write";
  import { local, works } from "$lib/mail";
  import { listed } from "$lib/words";
  import Fact from "../../parts/Fact.svelte";
  import Pick from "../../parts/Pick.svelte";
  import Ticks from "../../parts/Ticks.svelte";
  import Tool from "../../parts/Tool.svelte";
  import { ask } from "../../shell/asked.svelte";
  import { go, opened } from "../../shell/router.svelte";

  const mail = read("/v0/mailboxes"), users = read("/v0/users");
  let kind = $state<"own" | "shared">("shared"), who = $state(""), name = $state(""), title = $state(""), into = $state.raw<string[]>([]);
  const boxes = $derived(mail.value?.mailboxes ?? []);
  const without = $derived((users.value ?? []).filter((u) => u.active && !u.machine && !u.guest && !boxes.some((m) => m.name === u.username) && !mail.value?.shared.some((m) => m.name === u.username)).sort((a, b) => a.name.localeCompare(b.name)));
  const readers = $derived(boxes.filter((m) => m.person === "active").map((m) => ({ value: m.name, label: m.description })));
  const address = $derived(`${kind === "own" ? who : local(name)}@${mail.value?.domain}`);
  const taken = $derived(kind === "shared" && [...boxes, ...(mail.value?.shared ?? [])].some((m) => m.address === address));
  const odd = $derived(kind === "shared" && !!name.trim() && !works(local(name)));
  function begin(at: HTMLElement) {
    [kind, who, name, title, into] = [without.length ? "own" : "shared", without[0]?.username ?? "", "", "", []];
    ask(at, { title: "A new mailbox", yes: "Make it", fields, ready: () => (kind === "own" ? !!who : !!name.trim() && !odd && !taken), does });
  }
  async function does() {
    const to = address, shared = kind === "shared", key = shared ? local(name) : who;
    let made = false;
    try {
      await carry(async () => {
        if (!shared) return void (await send("post", "/v0/users/{name}/mailbox", { at: { name: key } }), (made = true));
        await send("post", "/v0/shared-mailboxes", { body: { name: key, description: title.trim() || key[0]!.toUpperCase() + key.slice(1) } });
        made = true;
        for (const username of into) await send("put", "/v0/shared-mailboxes/{name}/people/{username}", { at: { name: key, username }, body: { sends: true } });
      });
    } finally {
      if (made) go(opened(to));
    }
  }
</script>

{#snippet fields()}
  <Fact label="Kind">{#snippet control()}<Pick label="Kind" value={kind} options={[...(without.length ? [{ value: "own" as const, label: "For one person" }] : []), { value: "shared" as const, label: "Shared", hint: "Several read it, such as contact or invoices." }]} onpick={(v) => void (kind = v)} />{/snippet}</Fact>
  {#if kind === "own"}
    <Fact label="Person">{#snippet control()}<Pick label="Person" value={who} options={without.map((u) => ({ value: u.username, label: u.name }))} onpick={(v) => void (who = v)} />{/snippet}</Fact>
  {:else}
    <Fact label="Before the @">{#snippet control()}<Input aria-label="Before the @" placeholder="contact" bind:value={name} maxlength={64} autocomplete="off" autocapitalize="none" spellcheck={false} class="pointer-coarse:h-9" />{/snippet}</Fact>
    <Fact label="Name">{#snippet control()}<Input aria-label="Name" placeholder="Contact" bind:value={title} maxlength={60} autocomplete="off" class="pointer-coarse:h-9" />{/snippet}</Fact>
    <Fact label="Who reads it">{#snippet control()}<Ticks label="Who reads it" says={listed(readers.filter((r) => into.includes(r.value)).map((r) => r.label)) || "Nobody yet"} parts={[readers]} picked={into} yes="Done" onset={(to) => void (into = to)} />{/snippet}</Fact>
  {/if}
  <p class="px-1 py-1.5 text-muted-foreground" aria-live="polite">
    {#if odd}An address takes letters from a to z, digits, dots and dashes.{:else if taken}{address} is there already.{:else if kind === "own" || name.trim()}The address is {address}.{:else}Everyone who reads it can also answer in its name.{/if}
    {#if !boxes.length && !mail.value?.shared.length}It is the first one here, so this takes a few minutes.{/if}
  </p>
{/snippet}

<Tool label="A new mailbox" icon={AddIcon} does={begin} />
