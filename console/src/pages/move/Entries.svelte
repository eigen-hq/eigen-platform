<script lang="ts">
  // The entries at the company's domain (E-960), as the form at its provider
  // asks for them, each with a copy button and whether the world sees it
  // yet. Often somebody else looks after the domain: they get it as a
  // message to send on (E-1332). Who has never done this walks through it
  // with the agent.
  import Icon from "@cell/ui/Icon.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import { ask } from "../../shell/ask.svelte";
  import { entryName, entryNote, type Entry, type Move } from "../../lib/switchover";
  import Copy from "../guide/Copy.svelte";

  let { m, entries, later = false }: { m: Move; entries: Entry[]; /** Nothing waits for them yet: they show when asked for. */ later?: boolean } = $props();
  const open = $derived(entries.filter((e) => !e.set));
  let doer = $state<"" | "me" | "other">("");
  const by = $derived(doer || (later ? "" : "me"));
  const value = (e: Entry) => (e.type === "MX" ? e.value.replace(/^\d+\s+/, "") : e.value);
  const letter = $derived(
    [
      open.length === 1 ? `Please add this entry to the domain ${m.domain}:` : `Please add these entries to the domain ${m.domain}:`,
      ...open.map((e) => [`Type: ${e.type}`, `Name: ${entryName(e.name, m.domain ?? "")}`, `Value: ${value(e)}`, ...(e.type === "MX" ? ["Priority: 10"] : []), entryNote(e, m.title)].filter(Boolean).join("\n")),
      ...(entries.every((e) => e.when === "now") ? ["Everything else stays as it is."] : []),
    ].join("\n\n"),
  );
</script>

{#if by === "me"}<ul>
  {#each entries as e}
    <li class:set={e.set}>
      {#if e.set}
        <span class="ok"><Icon name="check" size={14} /></span><span class="t"><b>{e.type} {entryName(e.name, m.domain ?? "")}</b><small>is there</small></span>
      {:else}
        <div class="g">
          <div class="ty"><span class="cap2">Type</span><b>{e.type}</b></div>
          <Copy box label="Name" value={entryName(e.name, m.domain ?? "")} />
          <Copy box label={e.type === "MX" ? "Value, with priority 10" : "Value"} value={value(e)} />
        </div>
        {#if entryNote(e, m.title)}<p class="small">{entryNote(e, m.title)}</p>{/if}
      {/if}
    </li>
  {/each}
</ul>{:else if by === "other" && open.length}<div class="letter"><Copy box prose label="Send this to whoever looks after {m.domain}" value={letter} /></div>{/if}
{#if open.length && by}
  <Notice kind="wait">I look every minute and see it by myself. It can take the internet up to an hour.</Notice>
{/if}
{#if open.length}
  <div class="act">
    {#if by !== "me"}<button type="button" class="b" onclick={() => (doer = "me")}>{open.length === 1 ? "Show me the entry" : "Show me the entries"}</button>{/if}
    {#if by !== "other"}<button type="button" class="b" onclick={() => (doer = "other")}>Somebody else does that for us</button>{/if}
    {#if by === "me" && ask.can && ask.brain}<button type="button" class="b" onclick={() => ask.open(`I have never changed the entries of a domain. Where do I do that for ${m.domain}, and what exactly do I enter?`, `the entries of ${m.domain} for the move from ${m.title}`, true)}><Icon name="chat" size={14} />I have never done this</button>{/if}
  </div>
{/if}

<style>
  .letter {
    margin-bottom: var(--s4);
  }
  ul {
    display: grid;
    gap: var(--s3);
    margin: 0 0 var(--s4);
    padding: 0;
    list-style: none;
  }
  .g {
    display: grid;
    grid-template-columns: 76px minmax(0, 0.8fr) minmax(0, 1.4fr);
    gap: 8px;
  }
  .g :global(.box) {
    align-content: start;
  }
  .ty {
    padding: 12px 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-size: var(--t-sm);
  }
  .ty b {
    display: block;
    margin-top: 8px;
    font-weight: 600;
  }
  li .small {
    margin: 6px 4px 0;
  }
  .set {
    display: flex;
    align-items: center;
    gap: 10px;
    font-size: var(--t-sm);
  }
  .ok {
    display: grid;
    place-items: center;
    width: 24px;
    height: 24px;
    border-radius: 50%;
    background: var(--bg-page);
    color: var(--ok);
  }
  .t b {
    margin-right: 6px;
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .t small {
    color: var(--mute);
  }
  .act {
    margin-top: var(--s3);
  }
  @container sec (max-width: 620px) {
    .g {
      grid-template-columns: minmax(0, 1fr);
    }
    .ty {
      display: flex;
      gap: 8px;
    }
    .ty b {
      margin: 0;
    }
  }
</style>
