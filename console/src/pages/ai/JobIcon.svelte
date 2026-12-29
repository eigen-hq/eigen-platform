<script lang="ts" module>
  // A job of the cell's AI (E-1730), by its sign and in words.
  import type { components } from "../../lib/api/schema";
  export type Job = components["schemas"]["ModelJob"];
  export const JOB: Record<Job["job"], string> = { think: "Thinking", quick: "Quick work", image: "Pictures", video: "Videos", listen: "Dictation", speak: "Reading aloud" };
  /** The jobs with sound, which the cell's own models do unless somebody chose others (E-1732). */
  export const OWN: Partial<Record<Job["job"], string>> = { listen: "speech-to-text", speak: "text-to-speech" };
</script>

<script lang="ts">
  import Icon from "@cell/ui/Icon.svelte";
  let { job, size = 18 }: { job: Job["job"]; size?: number } = $props();
  const SIGN: Partial<Record<Job["job"], "ai" | "mic" | "aloud">> = { think: "ai", listen: "mic", speak: "aloud" };
  // Two signs the shared set does not have: Phosphor's image and video-camera (MIT).
  const own: Partial<Record<Job["job"], string>> = {
    image:
      "M216,40H40A16,16,0,0,0,24,56V200a16,16,0,0,0,16,16H216a16,16,0,0,0,16-16V56A16,16,0,0,0,216,40Zm0,16V158.75l-26.07-26.06a16,16,0,0,0-22.63,0l-20,20-44-44a16,16,0,0,0-22.62,0L40,149.37V56ZM40,172l52-52,80,80H40Zm176,28H194.63l-36-36,20-20L216,181.38V200ZM144,100a12,12,0,1,1,12,12A12,12,0,0,1,144,100Z",
    video:
      "M251.77,73a8,8,0,0,0-8.21.39L208,97.05V72a16,16,0,0,0-16-16H32A16,16,0,0,0,16,72V184a16,16,0,0,0,16,16H192a16,16,0,0,0,16-16V159l35.56,23.71A8,8,0,0,0,248,184a8,8,0,0,0,8-8V80A8,8,0,0,0,251.77,73ZM192,184H32V72H192V184Zm48-22.95-32-21.33V116.28L240,95Z",
  };
</script>

{#if own[job]}<svg viewBox="0 0 256 256" width={size} height={size} fill="currentColor" aria-hidden="true"><path d={own[job]} /></svg>{:else}<Icon name={SIGN[job] ?? "chat"} {size} />{/if}

<style>
  svg {
    flex: none;
    display: block;
  }
</style>
