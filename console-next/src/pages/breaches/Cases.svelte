<script lang="ts">
  // All cases in which people's data may have got out, the open ones first.
  import AddIcon from "phosphor-svelte/lib/PlusIcon";
  import CaseIcon from "phosphor-svelte/lib/WarningIcon";
  import BookIcon from "phosphor-svelte/lib/FileArrowDownIcon";
  import { read } from "$lib/api/read.svelte";
  import { make, save } from "$lib/api/write";
  import { left, stands, type Case } from "$lib/breach";
  import { holds, when } from "$lib/words";
  import Page from "../../parts/Page.svelte";
  import Rows from "../../parts/Rows.svelte";
  import Stand from "../../parts/Stand.svelte";
  import Tool from "../../parts/Tool.svelte";
  import { router } from "../../shell/router.svelte";
  import One from "./Case.svelte";
  import Tell from "./Tell.svelte";

  const cases = read("/v0/breaches");
  let find = $state(""), tell = $state<Tell>();
  const all = $derived(cases.value?.breaches ?? []);
  const shown = $derived(all.filter((b) => holds(find, b.what, b.people, b.data)));
  const parts = $derived([
    { title: "Open", items: shown.filter((b) => b.state === "open") },
    { title: "Decided", items: shown.filter((b) => b.state !== "open") },
  ]);
  const open = $derived(all.find((b) => b.id === router.open));
</script>

{#snippet mark(_: Case)}<CaseIcon class="size-5" />{/snippet}
{#snippet stand(b: Case)}<Stand {...stands(b)} />{/snippet}
{#snippet tools()}
  {#if all.length}<Tool label="Save the list of all cases" icon={BookIcon} does={() => make(() => save("/v0/breaches/register", "data-breaches.html"))} />{/if}
  <Tool label="Say that data got out" icon={AddIcon} does={(at) => tell?.begin(at)} />
{/snippet}

<Tell bind:this={tell} sees />
<Page of={[cases]} bind:find findLabel="Search cases" {tools}>
  <Rows
    label="What happened"
    {parts}
    {mark}
    key={(b) => b.id}
    name={(b) => b.what}
    columns={[
      { label: "Known since", width: "w-24", from: "lg", text: (b) => when(b.knownAt) },
      { label: "Time left", width: "w-36", from: "md", text: (b) => (b.state === "open" ? left(b) : "") },
      { label: "State", width: "w-36", cell: stand },
    ]}
    empty={find ? "No case found" : "No data got out"}
    emptyText={find ? undefined : "When a mail went to the wrong address or a stick is lost, say so here. The platform opens a case itself when an app was attacked or a computer is lost."}
  />
  {#snippet panel()}{#if open}<One b={open} places={cases.value!.authorities} />{/if}{/snippet}
</Page>
