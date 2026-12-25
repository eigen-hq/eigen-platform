<script lang="ts">
  // One answer for the record of processing (E-1262): what a question needs,
  // and what helps to answer it.
  import type { components, operations } from "../../lib/api/schema";
  import { ask } from "../../shell/ask.svelte";

  type View = components["schemas"]["Processing"];
  type Said = operations["setProcessing"]["requestBody"]["content"]["application/json"];
  let { question, activity, recipient, busy, onsay, onlater }: {
    question: View["open"][number];
    activity?: View["activities"][number];
    recipient?: View["recipients"][number];
    busy: boolean;
    onsay: (said: Said) => Promise<boolean>;
    /** Puts the question off, where another one waits. */
    onlater?: () => void;
  } = $props();

  // What stands in the fields when they open; from then on they are the person's.
  // svelte-ignore state_referenced_locally
  let text = $state(""), purpose = $state(activity?.purpose ?? ""), people = $state(activity?.people ?? ""), data = $state(activity?.data ?? ""), keeps = $state(activity?.keeps ?? "");
  const today = new Date().toLocaleDateString("en-CA");
  // svelte-ignore state_referenced_locally
  let signed = $state(recipient?.signed ?? "");
  const id = $props.id();

  const ready = $derived(question.kind === "app" ? !!people.trim() : question.kind === "contract" ? !!signed : !!text.trim());
  function send(e: SubmitEvent) {
    e.preventDefault();
    if (!ready || busy) return;
    void onsay(
      question.kind === "app"
        ? { apps: { [activity!.app!]: { purpose, people, data, keeps } } }
        : question.kind === "contract"
          ? { contracts: { [recipient!.key]: signed } }
          : { [question.kind]: text },
    );
  }
</script>

<form onsubmit={send}>
  {#if question.kind === "contact"}
    <label for="{id}t">Address, and a mail address or phone number</label>
    <input id="{id}t" bind:value={text} maxlength="500" autocomplete="off" placeholder="Hauptstr. 1, 10115 Berlin, privacy@example.com" />
  {:else if question.kind === "officer"}
    <p>In Germany a company needs one once 20 people work with such data all the time, or sooner with much sensitive data such as health.</p>
    <label for="{id}t">Name, and how to reach them</label>
    <input id="{id}t" bind:value={text} maxlength="500" autocomplete="off" placeholder="Eva Berg, privacy@example.com" />
  {:else if question.kind === "app"}
    <label for="{id}p">Whose data</label>
    <input id="{id}p" bind:value={people} maxlength="500" autocomplete="off" placeholder="Customers and staff" />
    <label for="{id}d">Which data</label>
    <input id="{id}d" bind:value={data} maxlength="500" autocomplete="off" placeholder="Names, phone numbers, appointments" />
    <label for="{id}w">What for</label>
    <input id="{id}w" bind:value={purpose} maxlength="500" autocomplete="off" />
    <label for="{id}k">How long it stays</label>
    <input id="{id}k" bind:value={keeps} maxlength="500" autocomplete="off" />
  {:else}
    <p>{recipient?.kind === "hosting" ? "Hosting companies have it ready in the customer area, often under data protection. Your own machines in your own rooms need none." : "Most have it ready on their website or in the customer area. Look for a data processing agreement, in German Auftragsverarbeitung, short AVV."}</p>
    <label for="{id}s">Signed on</label>
    <input id="{id}s" type="date" bind:value={signed} max={today} />
  {/if}
  <div class="go">
    <button class="b p" disabled={busy || !ready}>{busy ? "One moment …" : "Keep it"}</button>
    {#if question.kind === "officer"}<button type="button" class="b" disabled={busy} onclick={() => onsay({ officer: "none" })}>We need nobody</button>{/if}
    {#if question.kind === "contract"}<button type="button" class="b" disabled={busy} onclick={() => onsay({ contracts: { [recipient!.key]: "none" } })}>{recipient?.kind === "hosting" ? "They are our own machines" : "None needed"}</button>{/if}
    {#if question.kind === "app" && ask.can}<button type="button" class="b" onclick={() => ask.open(`Please find out what ${activity?.title} is for and whose data it holds, and put it into our record of processing.`, "Data protection", true)}>Find it out for me</button>{/if}
    {#if onlater}<button type="button" class="lk" onclick={onlater}>Ask me later</button>{/if}
  </div>
</form>

<style>
  form {
    display: grid;
    gap: 6px;
    max-width: 560px;
    margin-top: var(--s4);
  }
  p {
    margin: 0 0 var(--s2);
    font-size: var(--t-sm);
    color: var(--t2);
  }
  label {
    font-size: var(--t-sm);
    color: var(--t2);
  }
  input {
    font: inherit;
    color: var(--ink);
    background: var(--bg-page);
    border: 1px solid var(--edge);
    border-radius: var(--r-md);
    padding: 9px 12px;
    margin-bottom: 6px;
    min-width: 0;
  }
  input[type="date"] {
    justify-self: start;
  }
  .go {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s3);
    margin-top: var(--s2);
  }
  .lk {
    font-size: var(--t-sm);
  }
</style>
