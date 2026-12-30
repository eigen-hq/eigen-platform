import assert from "node:assert/strict";
import { test } from "node:test";
import { met } from "../stories/touched.ts";

const stories = [
  `import { story } from "./story.ts";
story("B6", async ({ must, as }) => {
  await must("The office gets it too.", async () => {
    await page.getByRole("button", { name: "New group" }).click();
    await sheet.getByRole("button", { name: \`Let \${lea.name} in\` }).click();
  });
});

story("B7", async ({ must }) => {
  await must("A New group is nothing here.", async () => expect(page.getByText(/^Dieser Link (geht|gilt) nicht mehr/)).toBeVisible());
  await page.getByRole("button", { name: "Undo" }).click();
});
`,
  `story("D6", async () => {
  const visit = opener(page);
});
`,
];
const lines = (...all: string[]) => met(stories, all, false);

test("a change names the stories that look for its words", () => {
  assert.deepEqual(lines(`  <button class="b" onclick={() => (open = true)}>New group</button>`), ["B6"]);
  assert.deepEqual(lines(`  yes: "New group from a list",`), ["B6"], "a second one with the same beginning breaks it too");
  assert.deepEqual(met([`story("B4", async () => { page.getByText(/^The app Passwords was down for \\d+ minutes?$/); });`], ["<b>{`${name} was down for ${lasted(ms)}`}</b>"], false), ["B4"], "a name and a number stand in it");
  assert.deepEqual(lines("  <b>Let {person.name} in</b>"), ["B6"]);
  assert.deepEqual(lines("  Dieser Link gilt nicht mehr."), ["B7"], "German words, and a pattern");
  assert.deepEqual(lines(`  title="Undo"`, "  <button>New group</button>"), ["B6", "B7"]);
});

test("what no story looks for names none", () => {
  assert.deepEqual(lines("  <p>Undo is everywhere</p>", "const undo = 1;"), [], "one word counts where it stands alone");
  assert.deepEqual(lines("  // New group"), [], "a comment is for nobody who uses it");
  assert.deepEqual(lines("  Newgroup"), []);
});

test("a changed page is met by every story that opens all of them", () => {
  assert.deepEqual(met(stories, ["  color: red;"], true), ["D6"]);
});
