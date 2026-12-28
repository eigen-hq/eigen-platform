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
