// Makes src/pages/machine/earth.json, the map the machines stand on: the land, the
// borders and the towns with their names, all in the units of one flat picture of the
// world (../src/pages/machine/earth.ts). The console draws it itself and asks nobody
// for a map.
//
//   node earth/make.ts <folder>
//
// The folder holds three files of Natural Earth (public domain), from the folder
// geojson of github.com/nvkelso/natural-earth-vector at ca96624a56bd (5.2.0-pre):
// ne_50m_land, ne_50m_admin_0_boundary_lines_land, ne_10m_populated_places_simple.
import { readFileSync, writeFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { at, plain } from "../src/pages/machine/earth.ts";

type Spot = [number, number];
type Feature = { properties: Record<string, string | number | null>; geometry: { type: string; coordinates: never } };
const folder = process.argv[2];
if (!folder) throw new Error("node earth/make.ts <folder with the three files>");
const read = (name: string): Feature[] => JSON.parse(readFileSync(`${folder}/${name}.geojson`, "utf8")).features;

/** How far a line may be off, in units: about three kilometers in the middle of Europe. */
const OFF = 0.8;
/** Without the points that hardly change its form (Douglas and Peucker). */
function simple(line: Spot[]): Spot[] {
  const keep = new Set([0, line.length - 1]);
  const look = (from: number, to: number) => {
    const [ax, ay] = line[from]!, [bx, by] = line[to]!, long = Math.hypot(bx - ax, by - ay);
    let far = 0, which = 0;
    for (let i = from + 1; i < to; i++) {
      const [x, y] = line[i]!;
      const off = long ? Math.abs((by - ay) * x - (bx - ax) * y + bx * ay - by * ax) / long : Math.hypot(x - ax, y - ay);
      if (off > far) [far, which] = [off, i];
    }
    if (far <= OFF) return;
    keep.add(which);
    look(from, which);
    look(which, to);
  };
  look(0, line.length - 1);
  return line.filter((_, i) => keep.has(i));
}

/** A line as a path, each point from the last one. */
function path(line: number[][], closed: boolean): string {
  const spots = simple(line.map(([long, lat]) => at(lat!, long!))).map(([x, y]): Spot => [Math.round(x), Math.round(y)]);
  let [x, y] = spots[0]!, d = `M${x} ${y}l`, steps = 0;
  for (const [nx, ny] of spots.slice(1)) {
    if (nx === x && ny === y) continue;
    d += `${steps && nx >= x ? " " : ""}${nx - x}${ny >= y ? " " : ""}${ny - y}`;
    [x, y] = [nx, ny];
    steps++;
  }
  return steps < (closed ? 3 : 1) ? "" : d + (closed ? "z" : "");
}
const lines = (f: Feature): number[][][] => ({ LineString: [f.geometry.coordinates], MultiLineString: f.geometry.coordinates, Polygon: f.geometry.coordinates, MultiPolygon: (f.geometry.coordinates as number[][][][]).flat() })[f.geometry.type]!;

const SOUTH = -60;
const land = read("ne_50m_land").flatMap(lines).filter((l) => l.some(([, lat]) => lat! > SOUTH)).map((l) => path(l, true)).join("");
const borders = read("ne_50m_admin_0_boundary_lines_land").filter((f) => String(f.properties.FEATURECLA).startsWith("International")).flatMap(lines).map((l) => path(l, false)).join("");

/** What people here call a town and Natural Earth does not say. */
const ALSO: Record<string, string> = { Geneva: "Genf", Milan: "Mailand", Rome: "Rom", Venice: "Venedig", Naples: "Neapel", Prague: "Prag", Warsaw: "Warschau", Brussels: "Brüssel", København: "Kopenhagen", Lisbon: "Lissabon", Athens: "Athen", Moscow: "Moskau", Bucharest: "Bukarest", Belgrade: "Belgrad", Kraków: "Krakau", Luxembourg: "Luxemburg", Strasbourg: "Straßburg", Singapore: "Singapur", "New Delhi": "Neu-Delhi", Nice: "Nizza" };
/** Small towns where many rented machines stand, and Natural Earth has none of them. */
const RENTED: [string, number, number][] = [["Falkenstein", 50.48, 12.37], ["Ashburn", 39.04, -77.49], ["Hillsboro", 45.52, -122.99], ["Roubaix", 50.69, 3.17], ["Gravelines", 50.99, 2.13]];

const all = read("ne_10m_populated_places_simple");
for (const name of Object.keys(ALSO)) if (!all.some((t) => t.properties.name === name)) throw new Error(`Natural Earth has no ${name}`);
const towns = [
  ...all.map(({ properties: p }) => ({ names: [p.name, p.nameascii, p.namepar, p.namealt, ALSO[String(p.name)]], many: Number(p.pop_max), at: at(Number(p.latitude), Number(p.longitude)) })),
  ...RENTED.map(([name, lat, long]) => ({ names: [name], many: 0, at: at(lat, long) })),
]
  // The biggest first: where several have a name, that one is meant.
  .sort((a, b) => b.many - a.many)
  .map((t) => `${[...new Set(t.names.flatMap((n) => (n ? String(n).split("|") : [])).map(plain).filter(Boolean))].join(",")};${t.at.map(Math.round).join(" ")}`)
  .join("\n");

const out = fileURLToPath(new URL("../src/pages/machine/earth.json", import.meta.url));
writeFileSync(out, `${JSON.stringify({ land, borders, towns }, null, 1)}\n`);
console.log({ land: land.length, borders: borders.length, towns: towns.length });
