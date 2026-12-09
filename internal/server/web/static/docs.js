// atp /docs — renders the embedded OpenAPI document client-side.
(function () {
  "use strict";

  var root = document.getElementById("spec-root");
  if (!root) return;

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = text;
    return node;
  }

  fetch("/openapi.json", { headers: { Accept: "application/json" } })
    .then(function (r) {
      if (!r.ok) throw new Error("HTTP " + r.status);
      return r.json();
    })
    .then(function (spec) {
      root.textContent = "";

      var info = el("section", "card spec-op");
      info.appendChild(el("h1", null, spec.info ? spec.info.title : "API"));
      if (spec.info && spec.info.description) {
        info.appendChild(el("p", "spec-summary", spec.info.description));
      }
      root.appendChild(info);

      var paths = spec.paths || {};
      Object.keys(paths).sort().forEach(function (path) {
        var ops = paths[path];
        Object.keys(ops).forEach(function (method) {
          var op = ops[method];
          if (!op.summary && !op.description) return;

          var card = el("section", "card spec-op");
          var line = el("div", "spec-pathline");
          line.appendChild(el("span", "chip chip-get", method.toUpperCase()));
          line.appendChild(el("span", "spec-path", path));
          card.appendChild(line);

          if (op.summary) card.appendChild(el("p", "spec-summary", op.summary));

          var params = op.parameters || [];
          if (params.length) {
            var table = el("table", "spec-table");
            var head = el("tr");
            ["Name", "In", "Type", "Description"].forEach(function (t) {
              head.appendChild(el("th", null, t));
            });
            table.appendChild(head);
            params.forEach(function (p) {
              var tr = el("tr");
              tr.appendChild(el("td", "spec-code", p.name));
              tr.appendChild(el("td", null, p.in || ""));
              var schema = p.schema || {};
              tr.appendChild(el("td", "spec-code", schema.type || "string"));
              tr.appendChild(el("td", null, p.description || ""));
              table.appendChild(tr);
            });
            card.appendChild(table);
          }

          var responses = op.responses || {};
          Object.keys(responses).sort().forEach(function (code) {
            var resp = responses[code];
            var row = el("p", "spec-resp");
            row.appendChild(el("span", "spec-code", code));
            row.appendChild(el("span", null, resp.description || ""));
            card.appendChild(row);
          });

          root.appendChild(card);
        });
      });
    })
    .catch(function (err) {
      root.textContent = "";
      root.appendChild(el("p", "empty", "Failed to load specification: " + err.message));
    });
})();