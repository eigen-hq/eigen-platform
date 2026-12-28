<script lang="ts">
  // All apps together, from the sides one looks at a single one: how they stand,
  // what they keep, and how safe that is.
  import { read } from "$lib/api/read.svelte";
  import { arriving, logoNames, type App } from "$lib/say";
  import { many, size, under, when } from "$lib/words";
  import { follow } from "../../shell/router.svelte";
  import Fact from "../../parts/Fact.svelte";
  import Line from "../../parts/Line.svelte";
  import Logo from "../../parts/Logo.svelte";
  import There from "../../parts/There.svelte";
  import { backupStands } from "./backed";
  import { standing } from "./warned";

  let { all, name, view }: { all: App[]; name: (a: App) => string; view: string } = $props();
  const inbox = read("/v0/inbox"), storage = read("/v0/storage"), backups = read("/v0/backups"), gaps = read("/v0/backup-gaps"), deploys = read("/v0/deploys");
  const coming = $derived((deploys.value ?? []).filter(arriving).length), left = $derived(storage.value?.leftovers?.length ?? 0);
  /** Its page. */
  const appAt = (a: App, view?: string) => `/apps?open=${encodeURIComponent(a.name)}${view ? `&view=${view}` : ""}`;
  const rank = (a: App) => ({ bad: 0, look: 1, none: 2 })[standing(inbox.value, a).tone ?? "none"];
  /** What needs somebody first, what simply runs last. */
  const states = $derived(under([...all].sort((a, b) => rank(a) - rank(b) || Number(!!standing(inbox.value, a).well) - Number(!!standing(inbox.value, b).well)), (a) => standing(inbox.value, a).say));

  const keeps = $derived(all.map((a) => ({ a, t: storage.value?.apps.find((s) => s.app === a.name) })).sort((x, y) => (y.t ? y.t.files + y.t.database : 0) - (x.t ? x.t.files + x.t.database : 0)));
  const sum = (of: "files" | "database") => keeps.reduce((n, k) => n + (k.t?.[of] ?? 0), 0);

  const safe = $derived(
    all
      .map((a) => {
        const done = (backups.value ?? []).filter((b) => b.app === a.name && b.phase === "Completed").sort((x, y) => y.createdAt.localeCompare(x.createdAt));
        return { a, newest: done[0]?.completedAt, stands: backupStands(gaps.value?.find((g) => g.app === a.name), done.length) };
      })
      // The unsafe ones first, then the oldest.
      .sort((x, y) => ({ bad: 0, look: 1, none: 2 })[x.stands.tone ?? "none"] - { bad: 0, look: 1, none: 2 }[y.stands.tone ?? "none"] || (x.newest ?? "").localeCompare(y.newest ?? "")),
  );
</script>

{#snippet logo(a: App)}<Logo names={logoNames(a)} title={name(a)} />{/snippet}

{#snippet list(href: string, n: number)}<a {href} onclick={follow} class="keyed rounded hover:underline hover:underline-offset-4">{many(n, "app")}</a>{/snippet}

{#if view === "about"}
  <Fact label="Apps" text={`${all.length}`} />
  {#each states as s (s.title)}
    <Fact label={s.title}>{#each s.items as a, i (a.name)}{i ? ", " : ""}<a href={appAt(a)} onclick={follow} class="keyed rounded hover:underline hover:underline-offset-4">{name(a)}</a>{/each}</Fact>
  {/each}
  {#if coming}<Fact label="On the way">{@render list("/apps/on-the-way", coming)}</Fact>{/if}
  {#if left}<Fact label="Removed">{@render list("/apps/removed", left)}</Fact>{/if}
{:else if view === "data"}
  <There of={[storage]}>
    {#if storage.value?.measured}
      <Fact label="All" text={size(sum("files") + sum("database"))} />
      <Fact label="Files" text={size(sum("files"))} />
      <Fact label="Databases" text={size(sum("database"))} />
      {#each keeps as { a, t } (a.name)}
        <Line text={name(a)} more={t ? size(t.files + t.database) : "Nothing"} href={appAt(a, "data")}>{#snippet mark()}{@render logo(a)}{/snippet}</Line>
      {/each}
    {:else}<p class="flex min-h-8 items-center px-1 text-muted-foreground">Not measured yet.</p>{/if}
  </There>
{:else}
  <There of={[backups, gaps]}>
    {#each safe as { a, newest, stands } (a.name)}
      <Line text={name(a)} {stands} more={newest ? when(newest) : stands.tone ? "" : stands.say} href={appAt(a, "backups")}>{#snippet mark()}{@render logo(a)}{/snippet}</Line>
    {/each}
  </There>
{/if}
