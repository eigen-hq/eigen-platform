// How long the room lasts, in German (src/lib/room.ts): "reicht etwa einen
// Tag", and after "in" in its other case: "in etwa einem Tag voll".
export * from "../../../src/lib/room.ts";

/** "etwa 6 Tage"; lasts(days, "in") is "etwa 6 Tagen". */
export function lasts(days: number, after?: "in"): string {
  if (!Number.isFinite(days)) return "";
  const one = after ? "einem" : "einen", n = after ? "n" : "";
  if (days < 1) return `weniger als ${one} Tag`;
  if (days < 14) return Math.round(days) === 1 ? `etwa ${one} Tag` : `etwa ${Math.round(days)} Tage${n}`;
  if (days < 60) return `etwa ${Math.round(days / 7)} Wochen`;
  if (days < 730) return `etwa ${Math.round(days / 30)} Monate${n}`;
  return `Jahre${n}`;
}
