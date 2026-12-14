// How the person wants the console and the agents to talk to them (E-552):
// technical detail or plain words. The settings page (/me) loads and saves
// them through the API; until then the plain default holds.
let tech = $state(false);

export const prefs = {
  /** The person chose "With technical detail": versions open, no glossary. */
  get tech() {
    return tech;
  },
  set tech(v: boolean) {
    tech = v;
  },
};
