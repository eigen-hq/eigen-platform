<script lang="ts">
  // A new group, with who is in it from the start.
  import AddIcon from "phosphor-svelte/lib/PlusIcon";
  import { Input } from "$lib/components/ui/input";
  import { read } from "$lib/api/read.svelte";
  import { carry, send } from "$lib/api/write";
  import { kinds, nameFor, setKind } from "$lib/people";
  import { personName } from "$lib/say";
  import { listed } from "$lib/words";
  import Fact from "../../parts/Fact.svelte";
  import Pick from "../../parts/Pick.svelte";
  import Ticks from "../../parts/Ticks.svelte";
  import Tool from "../../parts/Tool.svelte";
  import { ask } from "../../shell/asked.svelte";
  import { go, opened } from "../../shell/router.svelte";

  const groups = read("/v0/groups"), users = read("/v0/users");
  let title = $state(""), kind = $state("department"), into = $state.raw<string[]>([]);
  const could = $derived((users.value ?? []).filter((u) => u.active).sort((a, b) => a.name.localeCompare(b.name)));
  function begin(at: HTMLElement) {
    [title, kind, into] = ["", "department", []];
    ask(at, { title: "A new group", yes: "Make it", fields, ready: () => !!title.trim(), does });
  }
  async function does() {
    const name = nameFor(title, (groups.value ?? []).map((g) => g.name));
    let made = false;
    try {
      await carry(async () => {
        await send("post", "/v0/groups", { body: { name, title: title.trim(), ...setKind(kind) } });
        made = true;
        if (into.length) await send("patch", "/v0/groups/{name}/members", { at: { name }, body: { add: into } });
      });
    } finally {
      if (made) go(opened(name));
    }
  }
</script>

{#snippet fields()}
  <Fact label="Name">{#snippet control()}<Input aria-label="Name" bind:value={title} maxlength={60} autocomplete="off" class="pointer-coarse:h-9" />{/snippet}</Fact>
  <Fact label="Kind">{#snippet control()}<Pick label="Kind" value={kind} options={kinds(groups.value)} onpick={(v) => void (kind = v)} />{/snippet}</Fact>
  <Fact label="People">{#snippet control()}<Ticks label="People" says={listed(into.map((n) => personName(users.value, n))) || "Nobody yet"} parts={[could.map((u) => ({ value: u.username, label: u.name }))]} picked={into} yes="Done" onset={(to) => void (into = to)} />{/snippet}</Fact>
{/snippet}

<Tool label="A new group" icon={AddIcon} does={begin} />
