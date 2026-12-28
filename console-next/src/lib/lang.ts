/** The language this page speaks, picked before anything is drawn (public/theme.js). */
export const LANG: "de" | "en" = globalThis.document?.documentElement?.lang === "en" ? "en" : "de";
