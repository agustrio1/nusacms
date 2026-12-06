(function () {
  try {
    var root = document.documentElement;

    var mode = localStorage.getItem("nusa-theme") || "system";
    var dark =
      mode === "dark" ||
      (mode === "system" &&
        window.matchMedia("(prefers-color-scheme: dark)").matches);
    root.classList.toggle("dark", dark);
    root.dataset.theme = mode;

    if (localStorage.getItem("nusa-sidebar") === "collapsed") {
      root.dataset.sidebar = "collapsed";
    }
  } catch (e) {
    /* storage may be unavailable; fall back to defaults */
  }
})();