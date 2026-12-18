// The door's rules in words, and the form that holds one (E-545, E-578).
import { test } from "node:test";
import assert from "node:assert/strict";
import { blank, lacks, origins, ruleWords, targets, toForm, toRule, type Rule } from "../src/pages/apps/app/reach/rules.ts";

test("a rule reads as one sentence", () => {
  const say = (r: Omit<Rule, "name">) => ruleWords({ name: "x", ...r }, { lea: "Lea" });
  assert.equal(say({ effect: "allow", when: [{ countries: ["DE"] }, { places: ["Office"] }] }), "Lets in anyone from Germany or from Office");
  assert.equal(say({ effect: "allow", path: "/api", when: [{ people: ["lea"], countries: ["FR"] }] }), "In /api: lets in Lea from France");
  assert.equal(say({ effect: "deny", when: [{ countries: ["DE"] }], except: [{ places: ["Office"] }] }), "Keeps out anyone from Germany, but not from Office");
  assert.equal(say({ effect: "limit", limit: { perMinute: 60, maxBody: "2Mi" } }), "At most 60 requests a minute, uploads up to 2 MB for each visitor");
  assert.equal(say({ effect: "allow", direction: "out", when: [{ names: ["api.example.com"] }, { apps: true }] }), "It connects only to api.example.com or the cell's other apps");
});

test("the form and its rule say the same, and a rule it cannot hold stays out of it", () => {
  for (const f of [blank({ who: "groups", groups: ["finance"], countries: ["DE", "FR"], places: ["Office"], mesh: true }), blank({ effect: "deny", countries: ["DE"], target: "/api" }), blank({ target: "port:ssh", places: ["Office"] }), blank({ effect: "limit", perDay: 5, upload: 2 }), blank({ dir: "out", servers: ["a.example.com"], internet: true })]) {
    assert.equal(lacks(f), "");
    assert.deepEqual(toForm(toRule(f, [])), f);
  }
  for (const r of [{ effect: "allow", when: [{ addresses: ["192.0.2.0/24"] }] }, { effect: "deny", when: [{ countries: ["DE"] }], except: [{ mesh: true }] }, { effect: "signIn" }, { effect: "allow", when: [{ places: ["A"] }, { signedIn: true, countries: ["DE"] }] }] as Omit<Rule, "name">[])
    assert.equal(toForm({ name: "x", ...r }), undefined);
});

test("a name is never given twice, and an empty rule is none", () => {
  const f = blank({ countries: ["DE"] }), one = toRule(f, []), two = toRule(f, [one]);
  assert.notEqual(one.name, two.name);
  assert.ok(two.name.length <= 80);
  assert.notEqual(lacks(blank()), "");
  assert.notEqual(lacks(blank({ effect: "deny" })), "");
});

test("the picture asks for each place and country a rule names, and for everyone else", () => {
  const rules: Rule[] = [{ name: "a", effect: "allow", path: "/api", when: [{ countries: ["DE"] }] }];
  assert.deepEqual(origins(rules, [{ name: "Office", addresses: ["203.0.113.0/28"] }], true).map((o) => o.title), ["Office", "Germany", "Devices in the cell's network", "The rest of the world"]);
  assert.deepEqual(targets(rules, ["ssh"], true).map(([k]) => k), ["", "/api", "port:ssh"]);
});
