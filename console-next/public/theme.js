// Light or dark, as the device is set, and along when that changes.
(function () {
  var dark = window.matchMedia("(prefers-color-scheme: dark)");
  function paint() {
    document.documentElement.classList.toggle("dark", dark.matches);
  }
  paint();
  dark.addEventListener("change", paint);
})();
