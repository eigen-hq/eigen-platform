<script lang="ts">
  // What a private repository needs before the platform can read it.
  import { Input } from "$lib/components/ui/input";
  import { make } from "$lib/api/write";
  import { tokenAt, type Repo } from "$lib/repo.svelte";
  import Copied from "../../parts/Copied.svelte";
  import Fact from "../../parts/Fact.svelte";
  import Pick from "../../parts/Pick.svelte";
  let { repo }: { repo: Repo } = $props();
  const field = { autocomplete: "off", autocapitalize: "none", spellcheck: false, class: "pointer-coarse:h-9" } as const;
</script>

{#if repo.locked}
  <Fact label="Read it with">{#snippet control()}<Pick label="Read it with" value={repo.way} options={[{ value: "token", label: "A token", hint: "You make it where the repository is kept." }, { value: "key", label: "A key", hint: "The platform makes one, and you add it to the repository." }]} onpick={(way) => make(() => repo.pick(way))} />{/snippet}</Fact>
  {#if repo.way === "token"}
    <p class="px-1 py-1.5 text-muted-foreground">{tokenAt(repo.at.host)}</p>
    <Fact label="Token">{#snippet control()}<Input type="password" aria-label="Token" bind:value={repo.token} maxlength={8192} {...field} />{/snippet}</Fact>
    <Fact label="User">{#snippet control()}<Input aria-label="User" placeholder="Mostly not needed" bind:value={repo.user} maxlength={200} {...field} />{/snippet}</Fact>
  {:else if repo.seen?.publicKey}
    <p class="px-1 py-1.5 text-muted-foreground">Add this key to the repository's settings, as a deploy key that only reads.</p>
    <Copied label="Copy the key" text={repo.seen.publicKey} />
  {/if}
{/if}
