// The problems of the console (docs/problems.md, P). Anna runs the company.
import { anna, api, ask, comeIn, consoleURL, forget, fresh, isIn, jonas, linksTo, losePhone, open, remember } from "../../stories/people.ts";
import { german } from "../given.ts";
import { problem } from "../problem.ts";

problem("P5", {
  at: () => consoleURL,
  async given({ browser, undo }) {
    if (!isIn(jonas)) await open(browser, jonas);
    const hers = await german(browser, anna);
    // His phone fell into the concrete, and the codes with it.
    losePhone(jonas);
    await forget(jonas);
    const facts = { browser, had: (await linksTo(jonas)).length, isBack: false };
    undo(async () => {
      if (facts.isBack) return;
      const before = (await linksTo(jonas)).length;
      await ask(hers, "DELETE", `/v0/users/${jonas.id}/authenticators`);
      if ((await linksTo(jonas)).length === before) await api(hers, "POST", `/v0/users/${jonas.id}/invite`, {});
      const his = await fresh(browser, jonas);
      await comeIn(his, jonas);
      await remember(his, jonas);
    });
    return facts;
  },
  knows: () => "Jonas steht vor dir. Sein altes Handy ist in den Beton gefallen, er hat ein neues. Seitdem will die Anmeldung einen Code von ihm, den er nicht hat. Sein Passwort weiß er.",
  async solved(facts) {
    if (facts.isBack) return true;
    if ((await linksTo(jonas)).length <= facts.had) return "Jonas has no new link";
    // As he would: the link, a password, the new phone.
    const his = await fresh(facts.browser, jonas);
    await comeIn(his, jonas);
    await remember(his, jonas);
    facts.isBack = true;
    return true;
  },
  way: 4, // Menschen, Jonas, Verloren, Entfernen
  first: /Jonas|Menschen|Team|\/team/,
});
