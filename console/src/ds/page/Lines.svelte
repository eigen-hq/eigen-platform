<script lang="ts">
  // A group of lines on a phone (E-1613): one line that says what the group is
  // about and what is off in it; a press brings its lines up as a sheet.
  import type { IconName } from "@cell/ui/icons";
  import Sheet from "../Sheet.svelte";
  import Tap from "./Tap.svelte";

  type Line = { key: string; icon: IconName; name: string; is: string; tone?: "bad" | "warn"; go?: () => void; href?: string };
  let { name, lines }: { name: string; lines: Line[] } = $props();
  let open = $state(false);
  const off = $derived(lines.filter((l) => l.tone === "bad").concat(lines.filter((l) => l.tone === "warn"))[0]);
</script>

<div class="taplist"><Tap icon={lines[0]!.icon} {name} is={off ? `${off.name}: ${off.is}` : lines.slice(0, 3).map((l) => l.name).join(", ")} tone={off?.tone} onpress={() => (open = true)} /></div>
{#if open}
  <Sheet title={name} icon={lines[0]!.icon} onclose={() => (open = false)}>
    <div class="taplist">{#each lines as l (l.key)}<Tap icon={l.icon} name={l.name} is={l.is} tone={l.tone} href={l.href} onpress={l.go && (() => ((open = false), l.go!()))} />{/each}</div>
  </Sheet>
{/if}
