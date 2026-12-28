<script lang="ts">
  // Apps that are being set up: not here yet, or that did not get here.
  import { read } from "$lib/api/read.svelte";
  import { appCounts, appTitle, arriving, byWhom, personName, type Deploy } from "$lib/say";
  import { holds, stamp, upper } from "$lib/words";
  import { router } from "../shell/router.svelte";
  import Fact from "../parts/Fact.svelte";
  import Logo from "../parts/Logo.svelte";
  import Page from "../parts/Page.svelte";
  import Panel from "../parts/Panel.svelte";
  import Part from "../parts/Part.svelte";
  import Stand, { type Standing } from "../parts/Stand.svelte";
  import Tiles from "../parts/Tiles.svelte";

  const deploys = read("/v0/deploys"), apps = read("/v0/apps"), catalog = read("/v0/catalog"), users = read("/v0/users");
  let find = $state("");

  const stages: Record<Deploy["stage"], Standing> = {
    Queued: { say: "Waits its turn" },
    Reading: { say: "Being read" },
    Understood: { say: "Waits for its start", tone: "look" },
    WaitingForYou: { say: "Waits for you", tone: "look" },
    WaitingForApproval: { say: "Ready to install", tone: "look" },
    Build: { say: "Being prepared" },
    Start: { say: "Being installed" },
    Try: { say: "Tried on a copy" },
    Check: { say: "Being checked" },
    Ready: { say: "Runs" },
    Failed: { say: "Did not work", tone: "bad" },
    Cancelled: { say: "Called off" },
  };
  /** What it is known by so far: the name it will have, else that of where it comes from. */
  const id = (d: Deploy) => d.app ?? d.start?.name ?? d.proposedName ?? d.input.catalog ?? (d.input.url ?? d.input.file ?? d.name).split("/").at(-1)!.replace(/(\.zip|\.git|:[^:]*)$/, "");
  const name = (d: Deploy) => {
    const known = [apps.value, catalog.value].find((l) => l?.some((a) => a.name === id(d)));
    return known ? appTitle(known, id(d)) : upper(id(d).replaceAll("-", " "));
  };
  const from: Record<Deploy["input"]["kind"], string> = { git: "A Git repository", image: "A container image", compose: "A Compose file", manifest: "A manifest", catalog: "The catalog", upload: "An uploaded file", app: "An app that is here" };

  const all = $derived((deploys.value ?? []).filter(arriving));
  const shown = $derived(all.filter((d) => holds(find, name(d), id(d))));
  const parts = $derived(
    [
      { title: "Goes on with you", items: shown.filter((d) => stages[d.stage].tone === "look") },
      { title: "Under way", items: shown.filter((d) => !stages[d.stage].tone) },
      { title: "Did not work", items: shown.filter((d) => d.stage === "Failed") },
    ].filter((p) => p.items.length),
  );
  const open = $derived(all.find((d) => d.name === router.open));
</script>

<Page of={[deploys, apps, catalog, users]} counts={appCounts(apps.value, deploys.value)} bind:find findLabel="Search apps">
  <Tiles {parts} key={(d) => d.name} {name} empty={find ? "No app found" : "Nothing is on its way"} emptyText={find ? "Try another word." : "An app that is being set up shows up here until it runs."}>
    {#snippet picture(d)}<Logo names={[id(d)]} title={name(d)} large />{/snippet}
    {#snippet line(d)}<Stand {...stages[d.stage]} />{/snippet}
  </Tiles>
  {#snippet panel()}
    {#if open}
      <Panel title={name(open)}>
        {#snippet mark()}<Logo names={[id(open)]} title={name(open)} />{/snippet}
        <p class="px-1 pt-1.5 pb-3">{open.summary}</p>
        <Fact label="State"><Stand {...stages[open.stage]} /></Fact>
        <Fact label="For whom" text={open.start?.mode === "personal" ? `Only ${personName(users.value, open.start.owner ?? open.requester.name)}` : open.start ? "The company" : undefined} />
        <Fact label="Asked by" text={byWhom(users.value, open.requester)} />
        <Fact label="Since" text={stamp(open.createdAt)} />
        <Fact label="Comes from" text={from[open.input.kind]} />
        <Fact label="Address" text={open.input.url?.replace(/^https:\/\//, "") ?? open.input.file} />
        {#if open.asks?.length}
          <Part title="Wants to reach" count={open.asks.length}>
            {#each open.asks as a (a.key)}<p class="px-1 py-1.5">{upper(a.text)}</p>{/each}
          </Part>
        {/if}
      </Panel>
    {/if}
  {/snippet}
</Page>
