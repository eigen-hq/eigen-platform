<script lang="ts">
  // A day by which something ends: the ones people mean by it to pick from, or
  // another one by its date. It holds to that day's evening.
  import DoneIcon from "phosphor-svelte/lib/CheckIcon";
  import { Input } from "$lib/components/ui/input";
  import { closings, day, evening } from "$lib/words";
  import Pick from "./Pick.svelte";
  import Tool from "./Tool.svelte";

  const OTHER = "other";
  let { label, at, first, off = false, asked = false, onset }: {
    label: string;
    /** The time as the platform writes it, or `first`; none while another day is still to be typed. */
    at: string | undefined;
    /** What it can be besides a day: "No end". */
    first: { value: string; label: string; hint?: string };
    off?: boolean;
    /** Among fields that are sent together: what is typed counts at once. */
    asked?: boolean;
    onset: (at: string | undefined) => Promise<unknown> | void;
  } = $props();
  let other = $state(false), date = $state("");
  const quick = closings();
  const options = $derived([first, ...[...new Set([...(at && at !== first.value ? [at] : []), ...quick])].sort().map((t) => ({ value: t, label: day(t) })), { value: OTHER, label: "Another day" }]);
  const tomorrow = new Date(Date.now() + 864e5).toISOString().slice(0, 10);
  const typed = () => (date >= tomorrow ? evening(date) : undefined);
  function pick(v: string) {
    other = v === OTHER;
    if (!other) return onset(v);
    if (asked) return onset(typed());
  }
</script>

<Pick {label} {off} value={other ? OTHER : (at ?? first.value)} {options} onpick={pick} />
{#if other}
  <span class="flex w-full items-center gap-1 pb-1">
    <Input type="date" min={tomorrow} aria-label="{label}, the date" bind:value={date} oninput={() => asked && void onset(typed())} class="w-40 pointer-coarse:h-9" />
    {#if !asked}<Tool label="Set this day" icon={DoneIcon} does={async () => typed() && (await onset(typed()), (other = false))} />{/if}
  </span>
{/if}
