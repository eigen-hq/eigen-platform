<script lang="ts">
  // A done mark with a word (E-552).
  import Icon from "@cell/ui/Icon.svelte";

  let { text }: { text: string } = $props();
</script>

<span class="okm"><Icon name="check" size={14} />{text}</span>
