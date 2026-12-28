<script lang="ts">
  import { read } from "$lib/api/read.svelte";
  import type { components } from "$lib/api/schema";
  import { holds, stamp, when } from "$lib/words";
  import type { Standing } from "../parts/Stand.svelte";
  import { router } from "../shell/router.svelte";
  import Fact from "../parts/Fact.svelte";
  import Logo from "../parts/Logo.svelte";
  import Page from "../parts/Page.svelte";
  import Panel from "../parts/Panel.svelte";
  import Part from "../parts/Part.svelte";
  import Rows from "../parts/Rows.svelte";
  import Stand from "../parts/Stand.svelte";

  type Row = components["schemas"]["Vulnerabilities"]["apps"][number];
  const scan = read("/v0/vulnerabilities");
  let find = $state("");
  const all = $derived(scan.value?.apps ?? []);
  const bad = (a: Row) => (a.check?.counts?.critical ?? 0) + (a.check?.counts?.high ?? 0);
  const fixed = (a: Row) => (a.check?.fixable?.critical ?? 0) + (a.check?.fixable?.high ?? 0);
  const stands = (a: Row): Standing =>
    !a.check ? { say: "Not looked at yet" } : !bad(a) ? { say: "Nothing serious" } : !fixed(a) ? { say: "No fix out yet" } : !a.check.update ? { say: "Fix not here yet" } : a.takesUpdates ? { say: "Update comes by itself" } : { say: "Update is ready", tone: "look" };
  const shown = $derived(all.filter((a) => holds(find, a.title)).sort((a, b) => fixed(b) - fixed(a) || bad(b) - bad(a)));
  const parts = $derived([
    { title: "Looked at", items: shown.filter((a) => a.check) },
    { title: "Not looked at yet", items: shown.filter((a) => !a.check) },
  ]);
  const open = $derived(all.find((a) => a.app === router.open));
  const levels = [["critical", "Critical"], ["high", "High"], ["medium", "Medium"], ["low", "Low"], ["unknown", "Not rated"]] as const;
</script>

{#snippet mark(a: Row)}<Logo names={[a.app]} title={a.title} />{/snippet}
{#snippet stand(a: Row)}<Stand {...stands(a)} />{/snippet}

<Page of={[scan]} bind:find findLabel="Search apps" note={scan.value?.database.scanned ? `Last looked ${when(scan.value.database.scanned)}` : ""}>
  <Rows
    label="App"
    {parts}
    {mark}
    key={(a) => a.app}
    name={(a) => a.title}
    columns={[
      { label: "Serious", width: "w-16", from: "md", end: true, text: (a) => (a.check ? String(bad(a)) : "") },
      { label: "With a fix", width: "w-20", from: "lg", end: true, text: (a) => (a.check ? String(fixed(a)) : "") },
      { label: "State", width: "w-48", cell: stand },
    ]}
    empty="No app found"
  />
  {#snippet panel()}
    {#if open}
      <Panel title={open.title}>
        {#snippet mark()}<Logo names={[open.app]} title={open.title} />{/snippet}
        <Fact label="State">{@render stand(open)}</Fact>
        <Fact label="Update" text={open.check?.update ? `Version ${open.check.update}` : undefined} />
        <Fact label="Looked at" text={stamp(open.check?.at)} />
        {#if open.check}
          {@const c = open.check}
          <Part title="Known vulnerabilities">
            <div class="flex h-8 items-center px-1 text-xs text-muted-foreground"><span class="flex-1"></span><span class="w-20 text-right">All</span><span class="w-20 text-right">With a fix</span></div>
            {#each levels as [k, label] (k)}
              <div class="flex h-8 items-center px-1"><span class="flex-1">{label}</span><span class="w-20 text-right font-mono text-xs">{c.counts?.[k] ?? 0}</span><span class="w-20 text-right font-mono text-xs text-muted-foreground">{c.fixable?.[k] ?? 0}</span></div>
            {/each}
          </Part>
        {/if}
      </Panel>
    {/if}
  {/snippet}
</Page>
