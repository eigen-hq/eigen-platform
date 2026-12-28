<script lang="ts">
  // Apps that are being set up: not here yet, or that did not get here.
  import { read } from "$lib/api/read.svelte";
  import { appCounts, appTitle, arriving, byWhom, personName, plain, type Deploy } from "$lib/say";
  import { holds, stamp, upper } from "$lib/words";
  import Fact from "../parts/Fact.svelte";
  import Logo from "../parts/Logo.svelte";
  import Halves from "../parts/Halves.svelte";
  import Part from "../parts/Part.svelte";
  import Sheet from "../parts/Sheet.svelte";
  import Split from "../parts/Split.svelte";
  import Overview from "./app/Overview.svelte";
  import More, { type Deed } from "../parts/More.svelte";
  import Own from "./app/Own.svelte";
  import Next from "./app/Next.svelte";
  import { ask } from "../shell/asked.svelte";
  import { carry, send } from "$lib/api/write";
  import { admin, works } from "$lib/rights";
  import StopIcon from "phosphor-svelte/lib/ProhibitIcon";
  import Stand, { type Standing } from "../parts/Stand.svelte";

  const deploys = read("/v0/deploys"), apps = read("/v0/apps"), catalog = read("/v0/catalog"), users = read("/v0/users"), storage = read("/v0/storage"), me = read("/v0/whoami");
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

  const deeds = (d: Deploy): Deed[] =>
    d.stage === "Failed" || !(admin(me.value) || d.requester.name === me.value?.username)
      ? []
      : [{ label: "Call it off", icon: StopIcon, bad: true, does: (at) => ask(at, { title: `Call off ${name(d)}?`, text: "It is not set up, and leaves this list. You can start over at any time.", yes: "Call it off", bad: true, does: () => carry(() => send("post", "/v0/deploys/{name}/cancel", { at: { name: d.name } })) }) }];

  const all = $derived((deploys.value ?? []).filter(arriving));
  const shown = $derived(all.filter((d) => holds(find, name(d), id(d))));
  const parts = $derived(
    [
      { title: "Goes on with you", items: shown.filter((d) => stages[d.stage].tone === "look") },
      { title: "Under way", items: shown.filter((d) => !stages[d.stage].tone) },
      { title: "Did not work", items: shown.filter((d) => d.stage === "Failed") },
    ].filter((p) => p.items.length),
  );
</script>

{#snippet add()}<Own />{/snippet}

<Split
  tools={works(me.value) ? add : undefined}
  of={[deploys, apps, catalog, users]}
  counts={appCounts(apps.value, deploys.value, storage.value)}
  bind:find
  findLabel="Search apps"
  {parts}
  {all}
  key={(d) => d.name}
  {name}
  stands={(d) => stages[d.stage]}
  empty="Nothing is on its way"
  emptyText="An app that is being set up shows up here until it runs."
>
  {#snippet picture(d)}<Logo names={[id(d)]} title={name(d)} large />{/snippet}
  {#snippet line(d)}{from[d.input.kind]}{/snippet}
  {#snippet children(d)}
    {#snippet tools()}<More deeds={deeds(d)} />{/snippet}
    <Sheet of={d.name} title={name(d)} tools={deeds(d).length ? tools : undefined}>
      {#snippet mark()}<Logo names={[id(d)]} title={name(d)} />{/snippet}
      {#snippet children()}
        <Halves>
          {#key d.name + d.stage}<Next {d} name={name(d)} />{/key}
          <Fact label="State"><Stand {...stages[d.stage]} /></Fact>
          <Fact label="For whom" text={d.start?.mode === "personal" ? `Only ${personName(users.value, d.start.owner ?? d.requester.name)}` : d.start ? "The company" : undefined} />
          <Fact label="Asked by" text={byWhom(users.value, d.requester)} />
          <Fact label="Since" text={stamp(d.createdAt)} />
          <Fact label="Comes from" text={from[d.input.kind]} />
          <Fact label="Address" text={d.input.url?.replace(/^https:\/\//, "") ?? d.input.file} />
          {#snippet more()}
            {#if d.summary && d.stage !== "Failed" && !d.malware?.open}<Part title="How far it is"><p class="px-1 py-1.5">{plain(d.summary)}</p></Part>{/if}
          {/snippet}
        </Halves>
      {/snippet}
    </Sheet>
  {/snippet}
  {#snippet overview()}<Overview />{/snippet}
</Split>
