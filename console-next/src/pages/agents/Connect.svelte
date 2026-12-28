<script lang="ts">
  // Connects an agent of another company, or a system whose tools the agents use;
  // and gives a connected one another address or token.
  import { Input } from "$lib/components/ui/input";
  import { carry, Refused, send } from "$lib/api/write";
  import { everyOr, named } from "$lib/agents";
  import { read } from "$lib/api/read.svelte";
  import Fact from "../../parts/Fact.svelte";
  import Pick from "../../parts/Pick.svelte";
  import Ticks from "../../parts/Ticks.svelte";
  import { ask } from "../../shell/asked.svelte";
  import { go, opened } from "../../shell/router.svelte";
  import { save, type Outside, type What } from "./outside";

  const agents = read("/v0/agents"), remote = read("/v0/remote-agents"), servers = read("/v0/mcp-servers");
  let what = $state<What>("outside"), old = $state.raw<Outside>(), name = $state(""), does = $state(""), url = $state(""), by = $state.raw<string[]>(["ops"]);
  let token = $state(""), keeps = $state<"same" | "new" | "none">("none");
  const slug = $derived(name.trim().toLowerCase().normalize("NFD").replace(/[̀-ͯ]/g, "").replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "").slice(0, 40));
  const moved = $derived(!!old && url.trim() !== old.url);
  const way = $derived(keeps === "same" && moved ? "new" : keeps);
  const secure = $derived(/^https:\/\/[^\s/]+/i.test(url.trim()));

  export function begin(at: HTMLElement, kind: What, of?: Outside) {
    [what, old, name, does, url, by, token, keeps] = [kind, of, of?.name ?? "", of?.description ?? "", of?.url ?? "", of?.agents ?? ["ops"], "", of?.credential ? "same" : of ? "none" : "new"];
    ask(at, {
      title: of ? `Address and token of ${named(of.name)}` : kind === "outside" ? "Connect an agent of another company" : "Connect a system for the agents",
      text: of ? "The token goes only to this address." : kind === "outside" ? "Yours may then ask it by themselves, such as a supplier's order desk." : "Such as a wiki or a ticket desk. You then pick which of its tools the agents use.",
      yes: of ? "Save" : "Connect",
      fields,
      ready: () => !!slug && secure && (way !== "new" || !of || !!token.trim()),
      does: done,
    });
  }
  async function done() {
    const id = old?.name ?? slug;
    await carry(async () => {
      if (!old && [...(what === "outside" ? (remote.value ?? []) : (servers.value ?? []))].some((x) => x.name === id)) throw new Refused({ error: `${named(id)} is connected already`, detail: "Change that one, or take another name." });
      await save(what, { name: id, url: url.trim(), description: does.trim(), agents: by, readOnly: !moved ? old?.readOnly : [], version: old?.version }, way === "same" ? undefined : way === "none" ? (old ? "" : undefined) : token.trim() || undefined);
    });
    token = "";
    if (!old) go(opened(`${what}-${id}`));
  }
  const field = { autocomplete: "off", autocapitalize: "none", spellcheck: false, class: "pointer-coarse:h-9" } as const;
</script>

{#snippet fields()}
  {#if !old}
    <Fact label="Name">{#snippet control()}<Input aria-label="Name" placeholder={what === "outside" ? "Supplier desk" : "Wiki"} bind:value={name} maxlength={40} autocomplete="off" class="pointer-coarse:h-9" />{/snippet}</Fact>
    <Fact label="What it does">{#snippet control()}<Input aria-label="What it does" placeholder={what === "outside" ? "Stock and delivery dates" : "Finds and reads our pages"} bind:value={does} maxlength={500} autocomplete="off" class="pointer-coarse:h-9" />{/snippet}</Fact>
  {/if}
  <Fact label="Address">{#snippet control()}<Input type="url" aria-label="Address" placeholder="https://" bind:value={url} maxlength={2000} {...field} /><p class="w-full pt-1 text-muted-foreground">{url.trim() && !secure ? "It has to begin with https://." : what === "outside" ? "Its address for other agents (A2A)." : "Its address for agents (MCP)."}{moved && what === "tools" ? " At a new one you pick its tools anew." : ""}</p>{/snippet}</Fact>
  {#if !old}
    <Fact label="Used by">{#snippet control()}<Ticks label="Used by" yes="Done" says={everyOr(by)} parts={[[{ value: "*", label: "Every agent" }], (agents.value ?? []).map((a) => ({ value: a.name, label: named(a.name) }))]} picked={by} onset={(to) => void (by = to.includes("*") ? ["*"] : to)} />{/snippet}</Fact>
  {:else}
    <Fact label="Token">{#snippet control()}<Pick label="Token" value={way} options={[...(old?.credential && !moved ? [{ value: "same" as const, label: "Stays as it is" }] : []), { value: "new" as const, label: "Another one" }, { value: "none" as const, label: "None" }]} onpick={(v) => void (keeps = v)} />{/snippet}</Fact>
  {/if}
  {#if way === "new"}<Fact label={old ? "New token" : "Token"}>{#snippet control()}<Input type="password" aria-label={old ? "New token" : "Token"} placeholder={old ? "" : "Only if it asks for one"} bind:value={token} maxlength={8192} {...field} />{/snippet}</Fact>{/if}
{/snippet}
