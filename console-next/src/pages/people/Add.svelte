<script lang="ts">
  // Somebody new, asked for in a few words: the invitation goes out with the account.
  import AddIcon from "phosphor-svelte/lib/PlusIcon";
  import { Input } from "$lib/components/ui/input";
  import { read } from "$lib/api/read.svelte";
  import { carry, send } from "$lib/api/write";
  import { groupTicks, letsIn, pasted } from "$lib/people";
  import { appTitle } from "$lib/say";
  import Day from "../../parts/Day.svelte";
  import Fact from "../../parts/Fact.svelte";
  import Pick from "../../parts/Pick.svelte";
  import Ticks from "../../parts/Ticks.svelte";
  import Tool from "../../parts/Tool.svelte";
  import { ask } from "../../shell/asked.svelte";
  import { go, opened } from "../../shell/router.svelte";
  import { handOver, programPassword } from "./deeds";

  const groups = read("/v0/groups"), apps = read("/v0/apps");
  type Kind = "here" | "outside" | "program";
  let kind = $state<Kind>("here"), name = $state(""), email = $state(""), into = $state.raw<string[]>([]), opens = $state.raw<string[]>([]), until = $state<string | undefined>("");
  const ready = () => !!name.trim() && (kind !== "outside" || (email.includes("@") && until !== undefined));
  const titles = $derived(groupTicks(groups.value).flat().filter((t) => into.includes(t.value)).map((t) => t.label));

  function begin(at: HTMLElement) {
    [kind, name, email, into, opens, until] = ["here", "", "", [], [], ""];
    ask(at, { title: "Somebody new", yes: "Add them", fields, ready, does });
  }
  /** A line pasted from a mail holds both. */
  function typed(text: string) {
    if (!/\S@\S+\.\S/.test(text) || kind === "program") return (name = text);
    ({ name, email } = pasted(text));
  }
  async function does() {
    let made = "";
    await carry(async () => {
      const program = kind === "program";
      const u = await send("post", "/v0/users", {
        body: {
          name: name.trim(),
          ...(program ? { machine: true } : { invite: true, ...(email.trim() && { email: email.trim() }), groups: into }),
          ...(kind === "outside" && { guest: true, apps: opens, ...(until && { until }) }),
        },
      });
      made = u.username;
      if (program) await programPassword(u);
      // No mail reaches them: the way in is handed over.
      else if (!u.invite) handOver(u, await send("post", "/v0/users/{name}/invite", { at: { name: u.username } }));
    });
    go(opened(made));
  }
</script>

{#snippet fields()}
  <Fact label="Who">
    {#snippet control()}
      <Pick label="Who" value={kind} options={[{ value: "here", label: "Works here" }, { value: "outside", label: "From outside", hint: "A tax adviser, a freelancer, a customer. They open only what you pick." }, { value: "program", label: "A program", hint: "A script or a scanner that signs in by itself." }]} onpick={(v) => void (kind = v)} />
    {/snippet}
  </Fact>
  <Fact label="Name">{#snippet control()}<Input aria-label="Name" bind:value={() => name, typed} maxlength={100} autocomplete="off" class="pointer-coarse:h-9" />{/snippet}</Fact>
  {#if kind !== "program"}
    <Fact label="Mail">{#snippet control()}<Input type="email" aria-label="Mail" placeholder={kind === "here" ? "Can stay empty" : ""} bind:value={email} maxlength={254} autocomplete="off" class="pointer-coarse:h-9" />{/snippet}</Fact>
    {#if kind === "outside"}
      <Fact label="Opens">{#snippet control()}<Ticks label="Opens" says={opens.map((a) => appTitle(apps.value, a)).join(", ") || "No app yet"} parts={[letsIn(apps.value).map((a) => ({ value: a.name, label: appTitle(apps.value, a.name) }))]} picked={opens} yes="Done" onset={(to) => void (opens = to)} />{/snippet}</Fact>
      <Fact label="Gets in until">{#snippet control()}<Day label="Gets in until" at={until} first={{ value: "", label: "No end" }} asked onset={(t) => void (until = t)} />{/snippet}</Fact>
    {:else}
      <Fact label="Groups">{#snippet control()}<Ticks label="Groups" says={titles.join(", ") || "None"} parts={groupTicks(groups.value)} picked={into} yes="Done" onset={(to) => void (into = to)} />{/snippet}</Fact>
    {/if}
  {/if}
  <p class="px-1 py-1.5 text-muted-foreground">
    {#if kind === "program"}It gets a password of its own, shown to you once.{:else if email}They get an invitation by mail and choose their own password.{:else}Without an address you get a one-time password to hand over.{/if}
  </p>
{/snippet}

<Tool label="Somebody new" icon={AddIcon} does={begin} />
