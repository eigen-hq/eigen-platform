// A tool's sign-in comes back to the console, whose address the tools know.
// One that began on the assistant's own page (E-1710) says so in a cookie on
// the domain both share, and goes on to there.
export function beganThere(): boolean {
  if (!/(?:^|; )cell_tools=assistant/.test(document.cookie)) return false;
  const above = location.hostname.split(".").slice(1).join(".");
  document.cookie = `cell_tools=; path=/; max-age=0; samesite=lax${above.includes(".") ? `; domain=${above}; secure` : ""}`;
  return true;
}
