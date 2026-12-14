<script lang="ts">
  // The last line of an area page (E-552): the latest change here and the
  // way to all of them.
  let { text, href = "/changes", label }: { text: string; href?: string; label: string } = $props();
</script>

<div class="dlast"><span>{text}</span><a class="lk" {href}>Changes to {label} ›</a></div>
