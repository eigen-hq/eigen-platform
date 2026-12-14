// The typefaces a look can pick, self-hosted (OFL-1.1, E-548). The default
// loads with the console; another loads the first time someone picks it.
import "@fontsource-variable/plus-jakarta-sans";

const load: Record<string, () => Promise<unknown>> = {
  Inter: () => import("@fontsource-variable/inter"),
  "Red Hat Display": () => import("@fontsource-variable/red-hat-display"),
  Nunito: () => import("@fontsource-variable/nunito"),
  Figtree: () => import("@fontsource-variable/figtree"),
  "DM Sans": () => import("@fontsource-variable/dm-sans"),
  Manrope: () => import("@fontsource-variable/manrope"),
  Outfit: () => import("@fontsource-variable/outfit"),
  Quicksand: () => import("@fontsource-variable/quicksand"),
  Lexend: () => import("@fontsource-variable/lexend"),
  Rubik: () => import("@fontsource-variable/rubik"),
};

const loaded = new Set(["Plus Jakarta Sans"]);

/** Loads a typeface once; the page falls back to the system font until it is there. */
export function loadFont(name: string) {
  if (loaded.has(name) || !load[name]) return;
  loaded.add(name);
  load[name]().catch((e: unknown) => {
    loaded.delete(name);
    console.error(`typeface ${name} did not load`, e);
  });
}
