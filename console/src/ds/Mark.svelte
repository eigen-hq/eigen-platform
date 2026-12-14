<script lang="ts">
  // The product's mark: three blocks, as on the website.
  let { size = 24 }: { size?: number } = $props();
</script>

<svg viewBox="0 0 32 32" width={size} height={size} fill="currentColor" aria-hidden="true">
  <rect x="0" width="18" height="8" rx="1" />
  <path d="M0 11C0 10.4477 0.447715 10 1 10H17C17.5523 10 18 10.4477 18 11V17C18 17.5523 17.5523 18 17 18H1C0.447715 18 0 17.5523 0 17V11Z" />
  <path d="M32 31C32 31.5523 31.5523 32 31 32H9C8.44772 32 8 31.5523 8 31V25C8 24.4477 8.44772 24 9 24H23C23.5523 24 24 23.5523 24 23V9C24 8.44772 24.4477 8 25 8H31C31.5523 8 32 8.44772 32 9V31Z" />
</svg>
