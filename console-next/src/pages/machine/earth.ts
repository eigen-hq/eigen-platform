// Where a place is on the map, by the name somebody gave it. The map is flat, as
// everybody knows it (Mercator), WIDE units around the earth; earth/make.ts draws it.
export type Earth = { land: string; borders: string; /** One a line, the biggest first: its names; where it is. */ towns: string };
export type Spot = [x: number, y: number];

export const WIDE = 18000;
export const at = (lat: number, long: number): Spot => {
  const turn = (Math.max(-85, Math.min(85, lat)) * Math.PI) / 180;
  return [((long + 180) / 360) * WIDE, (0.5 - Math.log(Math.tan(Math.PI / 4 + turn / 2)) / (2 * Math.PI)) * WIDE];
};

/** A name as it is compared: small letters without marks, words by one space. */
export const plain = (name: string) =>
  name
    .toLowerCase()
    .replace(/ß/g, "ss")
    .normalize("NFD")
    .replace(/\p{M}/gu, "")
    .replace(/[^\p{L}\p{N}]+/gu, " ")
    .trim();

const known = new WeakMap<Earth, Map<string, Spot>>();
function names(earth: Earth) {
  let all = known.get(earth);
  if (!all) {
    known.set(earth, (all = new Map()));
    for (const town of earth.towns.split("\n")) {
      const [called, where] = town.split(";") as [string, string];
      const [x, y] = where.split(" ").map(Number) as Spot;
      for (const name of called.split(",")) if (!all.has(name)) all.set(name, [x, y]);
    }
  }
  return all;
}

/** The town a place names, also among other words ("Office Berlin"): the most words
 *  that are one count, and of those the last. Undefined where it names none. */
export function find(earth: Earth, place: string): Spot | undefined {
  const all = names(earth);
  // As it is written, and with ü written as ue.
  for (const said of [plain(place), plain(place).replace(/([aou])e/g, "$1")]) {
    const words = said.split(" ");
    for (let many = words.length; many > 0; many--)
      for (let from = words.length - many; from >= 0; from--) {
        const spot = all.get(words.slice(from, from + many).join(" "));
        if (spot) return spot;
      }
  }
}
