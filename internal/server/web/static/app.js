// atp dashboard enhancements. All optional: the page works without JS.
(function () {
  "use strict";

  // --- Quick redirect form ---
  var form = document.getElementById("quick-redirect");
  if (form) {
    var portInput = document.getElementById("qr-port");
    var pathInput = document.getElementById("qr-path");
    var preview = document.getElementById("qr-preview");

    function target() {
      var port = (portInput.value || "").trim();
      var path = (pathInput.value || "").trim();
      if (!/^\d{1,5}$/.test(port)) return null;
      var p = path.replace(/^\/+/, "");
      return "/" + port + (p ? "/" + p : "/");
    }

    function updatePreview() {
      var t = target();
      preview.textContent = t ? "\u2192 " + location.origin + t : "";
    }

    portInput.addEventListener("input", updatePreview);
    pathInput.addEventListener("input", updatePreview);

    form.addEventListener("submit", function (e) {
      e.preventDefault();
      var t = target();
      if (t) { location.href = t; }
    });
  }

  // --- Copy buttons ---
  document.querySelectorAll("[data-copy]").forEach(function (btn) {
    btn.addEventListener("click", function () {
      var text = btn.getAttribute("data-copy");
      var done = function () {
        var old = btn.textContent;
        btn.textContent = "Copied!";
        setTimeout(function () { btn.textContent = old; }, 1200);
      };
      if (navigator.clipboard && navigator.clipboard.writeText) {
        navigator.clipboard.writeText(text).then(done, done);
      } else {
        var ta = document.createElement("textarea");
        ta.value = text;
        document.body.appendChild(ta);
        ta.select();
        try { document.execCommand("copy"); } catch (_) {}
        document.body.removeChild(ta);
        done();
      }
    });
  });
})();