// Which town a machine's place names, as people write it.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { at, find, type Earth } from "../src/pages/machine/earth.ts";

const earth: Earth = JSON.parse(readFileSync(new URL("../src/pages/machine/earth.json", import.meta.url), "utf8"));
const stands = (place: string, lat: number, long: number) => {
  const spot = find(earth, place), [x, y] = at(lat, long);
  assert.ok(spot && Math.hypot(spot[0] - x, spot[1] - y) < 15, `${place} is at ${spot}, not at ${[x, y]}`);
};

test("a town by each of its names", () => {
  for (const name of ["München", "Muenchen", "munich"]) stands(name, 48.14, 11.58);
  for (const name of ["Köln", "Koeln", "Cologne"]) stands(name, 50.94, 6.96);
  stands("Kopenhagen", 55.68, 12.57);
  stands("Falkenstein", 50.48, 12.37);
});
test("the biggest of several with one name", () => {
  stands("frankfurt", 50.11, 8.68);
  stands("London", 51.51, -0.13);
});
test("a town among other words", () => {
  stands("Büro Berlin", 52.52, 13.4);
  stands("Rack 3, Hamburg", 53.55, 10);
});
test("no town, no guess", () => {
  for (const place of ["", "Keller", "Office", "Serverraum", "eu-central"]) assert.equal(find(earth, place), undefined, place);
});
