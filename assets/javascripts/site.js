/* Website of eksdemo: copy buttons, catalog and table filters, and the home page animations.
   No dependency. Every page works without this file: the content is in the HTML, the script only filters and animates. */
(function () {
  "use strict";

  var reduced = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  document.documentElement.classList.add("ek-js");

  function all(selector, root) {
    return Array.prototype.slice.call((root || document).querySelectorAll(selector));
  }

  function wait(ms) {
    return new Promise(function (resolve) { setTimeout(resolve, ms); });
  }

  /* ---------------------------------------------------------------- copy buttons */

  function copyText(text) {
    if (navigator.clipboard && window.isSecureContext) {
      return navigator.clipboard.writeText(text);
    }
    var area = document.createElement("textarea");
    area.value = text;
    area.setAttribute("readonly", "");
    area.style.position = "fixed";
    area.style.opacity = "0";
    document.body.appendChild(area);
    area.select();
    var ok = document.execCommand("copy");
    document.body.removeChild(area);
    return ok ? Promise.resolve() : Promise.reject(new Error("copy refused"));
  }

  document.addEventListener("click", function (event) {
    var button = event.target.closest("[data-ek-copy]");
    if (!button) { return; }
    var label = button.textContent;
    copyText(button.getAttribute("data-ek-copy")).then(function () {
      button.textContent = "Copied";
      button.setAttribute("data-ek-copied", "");
    }, function () {
      button.textContent = "Select and copy";
    }).then(function () {
      setTimeout(function () {
        button.textContent = label;
        button.removeAttribute("data-ek-copied");
      }, 1600);
    });
  });

  /* ---------------------------------------------------------------- catalog page */

  all("[data-ek-catalog]").forEach(function (catalog) {
    /* A card is one `eksdemo install` command. It holds one application, or the applications of a group. */
    var cards = all(".ek-card", catalog);
    var members = all(".ek-member", catalog);
    var search = catalog.querySelector("[data-ek-search]");
    var tested = catalog.querySelector("input[data-ek-tested]");
    var inDemo = catalog.querySelector("input[data-ek-demo]");
    var chips = all("[data-ek-cat].ek-chip", catalog);
    var count = catalog.querySelector("[data-ek-count]");
    var empty = catalog.querySelector("[data-ek-empty]");
    var category = "all";

    function apply() {
      var words = search.value.toLowerCase().split(/\s+/).filter(Boolean);
      var shown = 0;
      cards.forEach(function (card) {
        var inCategory = category === "all" || card.getAttribute("data-ek-cat") === category;
        var visible = 0;
        all(".ek-member", card).forEach(function (member) {
          var text = member.getAttribute("data-ek-text");
          var match = inCategory &&
            (!tested.checked || member.getAttribute("data-ek-tested") === "1") &&
            (!inDemo.checked || member.getAttribute("data-ek-demo") === "1") &&
            words.every(function (word) { return text.indexOf(word) !== -1; });
          member.hidden = !match;
          if (match) { visible += 1; }
        });
        card.hidden = visible === 0;
        shown += visible;
      });
      count.textContent = shown === members.length
        ? members.length + " applications"
        : shown + " of " + members.length + " applications";
      empty.hidden = shown !== 0;
    }

    chips.forEach(function (chip) {
      chip.addEventListener("click", function () {
        category = chip.getAttribute("data-ek-cat");
        chips.forEach(function (other) { other.setAttribute("aria-pressed", String(other === chip)); });
        apply();
      });
    });
    search.addEventListener("input", apply);
    tested.addEventListener("change", apply);
    inDemo.addEventListener("change", apply);

    /* "?app=karpenter" opens the page already filtered. Not "q": the site search owns that parameter. */
    var query = new URLSearchParams(window.location.search).get("app");
    if (query) {
      search.value = query;
      apply();
    }
  });

  /* ---------------------------------------------------------------- filtered tables */

  all("[data-ek-table]").forEach(function (box) {
    var rows = all("tbody tr", box);
    var search = box.querySelector("[data-ek-search]");
    var empty = box.querySelector("[data-ek-empty]");
    search.addEventListener("input", function () {
      var words = search.value.toLowerCase().split(/\s+/).filter(Boolean);
      var shown = 0;
      rows.forEach(function (row) {
        var text = row.getAttribute("data-ek-text");
        var match = words.every(function (word) { return text.indexOf(word) !== -1; });
        row.hidden = !match;
        if (match) { shown += 1; }
      });
      empty.hidden = shown !== 0;
    });
  });

  /* ---------------------------------------------------------------- home: terminal */

  all("[data-ek-term]").forEach(function (term) {
    var code = term.querySelector("code");
    var replay = term.querySelector("[data-ek-replay]");
    var parts = all(".ek-line, [data-ek-note], [data-ek-out]", code);
    var texts = parts.map(function (part) {
      var typed = part.querySelector("[data-ek-type]");
      return typed ? typed.textContent : null;
    });
    var run = 0;

    function play() {
      var mine = ++run;
      replay.hidden = true;
      parts.forEach(function (part, i) {
        part.setAttribute("data-ek-off", "");
        if (texts[i] !== null) { part.querySelector("[data-ek-type]").textContent = ""; }
      });

      var chain = wait(500);
      parts.forEach(function (part, i) {
        chain = chain.then(function () {
          if (mine !== run) { return; }
          part.removeAttribute("data-ek-off");
          if (texts[i] === null) {
            return wait(part.hasAttribute("data-ek-out") ? 900 : 250);
          }
          var typed = part.querySelector("[data-ek-type]");
          var typing = Promise.resolve();
          texts[i].split("").forEach(function (letter) {
            typing = typing.then(function () {
              if (mine !== run) { return; }
              typed.textContent += letter;
              return wait(18 + Math.random() * 28);
            });
          });
          return typing.then(function () { return wait(650); });
        });
      });
      chain.then(function () {
        if (mine === run) { replay.hidden = false; }
      });
    }

    replay.addEventListener("click", play);
    if (!reduced) { play(); }
  });

  /* ---------------------------------------------------------------- home: reveal on scroll, counters */

  function countUp(node) {
    var goal = parseInt(node.getAttribute("data-ek-count-to"), 10);
    var start = null;
    function frame(now) {
      if (start === null) { start = now; }
      var progress = Math.min((now - start) / 900, 1);
      node.textContent = String(Math.round(goal * (1 - Math.pow(1 - progress, 3))));
      if (progress < 1) { requestAnimationFrame(frame); }
    }
    requestAnimationFrame(frame);
  }

  var revealed = all("[data-ek-reveal], [data-ek-count-to]");
  if (revealed.length && "IntersectionObserver" in window && !reduced) {
    var observer = new IntersectionObserver(function (entries) {
      entries.forEach(function (entry) {
        if (!entry.isIntersecting) { return; }
        observer.unobserve(entry.target);
        if (entry.target.hasAttribute("data-ek-reveal")) {
          entry.target.setAttribute("data-ek-reveal", "in");
        } else {
          countUp(entry.target);
        }
      });
    }, { threshold: 0.3 });
    revealed.forEach(function (node) { observer.observe(node); });
  } else {
    all("[data-ek-reveal]").forEach(function (node) { node.setAttribute("data-ek-reveal", "in"); });
  }

  /* ---------------------------------------------------------------- home: screenshot tabs */

  all("[data-ek-shots]").forEach(function (shots) {
    var tabs = all("[role=tab]", shots);
    function select(tab) {
      tabs.forEach(function (other) {
        var on = other === tab;
        other.setAttribute("aria-selected", String(on));
        other.tabIndex = on ? 0 : -1;
        document.getElementById(other.getAttribute("aria-controls")).hidden = !on;
      });
    }
    tabs.forEach(function (tab, i) {
      tab.tabIndex = i === 0 ? 0 : -1;
      tab.addEventListener("click", function () { select(tab); });
      tab.addEventListener("keydown", function (event) {
        var step = event.key === "ArrowRight" ? 1 : event.key === "ArrowLeft" ? -1 : 0;
        if (!step) { return; }
        var next = tabs[(i + step + tabs.length) % tabs.length];
        select(next);
        next.focus();
      });
    });
  });
}());
