// German, till somebody picks another language (src/lib/language.ts); the platform's pages share the choice.
(function () {
  var lang = (/(?:^|; )cell_lang=(\w+)/.exec(document.cookie) || [])[1] === "en" ? "en" : "de";
  document.documentElement.lang = lang;
  window.german = lang === "de";
})();
// Light or dark, as the person set it or the device is, and along when that changes.
(function () {
  var dark = window.matchMedia("(prefers-color-scheme: dark)");
  function paint() {
    var set = localStorage.getItem("theme");
    document.documentElement.classList.toggle("dark", set === "dark" || (set !== "light" && dark.matches));
  }
  paint();
  dark.addEventListener("change", paint);
  window.addEventListener("theme", paint);
})();
