(function () {
  "use strict";

  var root = document.documentElement;
  var list = document.getElementById("records");
  var cards = list ? Array.prototype.slice.call(list.querySelectorAll(".card")) : [];
  var filtered = document.getElementById("filtered");
  var shown = document.getElementById("shown");
  var search = document.getElementById("q");
  var rocker = document.getElementById("view");
  var keys = Array.prototype.slice.call(document.querySelectorAll(".key"));
  var syncBtn = document.getElementById("sync");
  var syncState = document.getElementById("sync-state");
  var syncError = document.getElementById("sync-error");
  var dialog = document.getElementById("detail");

  var collator = typeof Intl !== "undefined" && Intl.Collator
    ? new Intl.Collator(undefined, { sensitivity: "base", numeric: true })
    : null;

  // Anything a stale localStorage entry remembers from an older build (the
  // removed "date" sort, for instance) falls back to the default.
  var SORT_KEYS = ["artist", "title", "year", "genre"];

  var pollTimer = null;
  var resetTimer = null;

  function save(key, value) {
    try {
      localStorage.setItem(key, value);
    } catch (e) {}
  }

  function sortKey() {
    var key = root.dataset.sort;
    return SORT_KEYS.indexOf(key) === -1 ? "artist" : key;
  }

  function sortDir() {
    var d = root.dataset.dir;
    return d === "asc" || d === "desc" ? d : "asc";
  }

  function compareText(a, b) {
    return collator ? collator.compare(a, b) : (a < b ? -1 : a > b ? 1 : 0);
  }

  // Undated records and records with no genre always sort last, whichever way
  // the list is pointing.
  function isMissing(value) {
    return value === null || value === undefined || value === "";
  }

  function numericValue(card, key) {
    if (key !== "year") return null;
    var raw = parseInt(card.dataset.year, 10);
    return isNaN(raw) || raw === 0 ? null : raw;
  }

  function textValue(card, key) {
    if (key === "title") return card.dataset.title || "";
    if (key === "genre") return card.dataset.genre || "";
    return card.dataset.artist || "";
  }

  /* ---------- sorting ---------- */

  function applySort() {
    if (!list || !cards.length) return;

    var key = sortKey();
    var sign = sortDir() === "desc" ? -1 : 1;
    var numeric = key === "year";

    var sorted = cards.slice().sort(function (a, b) {
      var av = numeric ? numericValue(a, key) : textValue(a, key);
      var bv = numeric ? numericValue(b, key) : textValue(b, key);

      if (isMissing(av) || isMissing(bv)) {
        if (isMissing(av) && isMissing(bv)) return 0;
        return isMissing(av) ? 1 : -1;
      }

      var cmp = numeric ? av - bv : compareText(av, bv);
      if (cmp !== 0) return cmp * sign;
      return compareText(a.dataset.title || "", b.dataset.title || "");
    });

    cards = sorted;
    rebuildList();
  }

  /* ---------- genre dividers ---------- */

  // Sorted by genre the list reads as labelled sections. rebuildList() drops a
  // divider in front of each run of records sharing a primary genre, and emits
  // none at all for every other sort key.
  function clearBands() {
    var bands = list.querySelectorAll(".genre-band");
    for (var i = 0; i < bands.length; i++) {
      bands[i].parentNode.removeChild(bands[i]);
    }
  }

  function rebuildList() {
    if (!list) return;
    clearBands();

    var withBands = sortKey() === "genre";
    var frag = document.createDocumentFragment();
    var last = null;

    for (var i = 0; i < cards.length; i++) {
      var genre = cards[i].dataset.genre || "";
      // A record with no genre gets no divider; it still sorts last, just
      // under the heading of whatever came before it.
      if (withBands && genre && genre !== last) {
        last = genre;
        var band = document.createElement("li");
        band.className = "genre-band";
        band.dataset.genre = genre;
        band.textContent = genre;
        frag.appendChild(band);
      }
      frag.appendChild(cards[i]);
    }

    list.appendChild(frag);
    syncBands();
  }

  // A divider whose whole group is filtered out would sit alone above nothing.
  function syncBands() {
    if (!list) return;
    var bands = list.querySelectorAll(".genre-band");
    for (var i = 0; i < bands.length; i++) {
      var genre = bands[i].dataset.genre || "";
      var live = false;
      for (var j = 0; j < cards.length; j++) {
        if (!cards[j].hidden && (cards[j].dataset.genre || "") === genre) {
          live = true;
          break;
        }
      }
      bands[i].hidden = !live;
    }
  }

  function markPressedKey() {
    keys.forEach(function (button) {
      button.setAttribute("aria-pressed", button.dataset.sort === sortKey() ? "true" : "false");
    });
  }

  function chooseSort(key) {
    if (key === sortKey()) {
      root.dataset.dir = sortDir() === "asc" ? "desc" : "asc";
    } else {
      root.dataset.sort = key;
      root.dataset.dir = "asc";
    }
    save("lib.sort", root.dataset.sort);
    save("lib.dir", root.dataset.dir);
    markPressedKey();
    applySort();
  }

  keys.forEach(function (button) {
    button.addEventListener("click", function () {
      chooseSort(button.dataset.sort);
    });
  });

  /* ---------- search ---------- */

  function applyFilter() {
    if (!cards.length) return;

    var query = ((search && search.value) || "").trim().toLowerCase();
    var visible = 0;

    for (var i = 0; i < cards.length; i++) {
      var card = cards[i];
      var haystack = ((card.dataset.artist || "") + " " + (card.dataset.title || "")).toLowerCase();
      var match = query === "" || haystack.indexOf(query) !== -1;
      card.hidden = !match;
      if (match) visible++;
    }

    if (shown) shown.textContent = String(visible);
    if (filtered) filtered.hidden = visible !== 0;
    if (list) list.hidden = visible === 0;
    syncBands();
  }

  if (search) search.addEventListener("input", applyFilter);

  /* ---------- grid / list rocker ---------- */

  function paintView() {
    var view = root.dataset.view === "list" ? "list" : "grid";
    root.dataset.view = view;
    if (rocker) rocker.setAttribute("aria-checked", view === "grid" ? "true" : "false");
  }

  function toggleView() {
    var next = root.dataset.view === "list" ? "grid" : "list";
    root.dataset.view = next;
    save("lib.view", next);
    paintView();
  }

  if (rocker) {
    rocker.addEventListener("click", toggleView);
    rocker.addEventListener("keydown", function (event) {
      if (event.key === "Enter" || event.key === " " || event.key === "Spacebar") {
        event.preventDefault();
        toggleView();
      }
    });
  }

  /* ---------- detail dialog ---------- */

  if (dialog && list) {
    list.addEventListener("click", function (event) {
      var hit = event.target.closest ? event.target.closest(".card__hit") : null;
      if (!hit) return;

      var card = hit.closest(".card");
      var template = card && card.querySelector("template");
      if (!template) return;

      dialog.textContent = "";
      dialog.appendChild(template.content.cloneNode(true));

      if (typeof dialog.showModal === "function") dialog.showModal();
      else dialog.setAttribute("open", "");

      var close = dialog.querySelector(".detail__close");
      if (close) {
        close.addEventListener("click", function () {
          if (typeof dialog.close === "function") dialog.close();
          else dialog.removeAttribute("open");
        });
      }
    });

    dialog.addEventListener("click", function (event) {
      if (event.target === dialog) dialog.close();
    });
  }

  /* ---------- sync ---------- */

  function setButton(state, label) {
    if (!syncBtn) return;
    syncBtn.dataset.state = state;
    var text = syncBtn.querySelector(".sync__label");
    if (text && label) text.textContent = label;
  }

  function paintStatus(status) {
    if (syncState) {
      syncState.dataset.status = status.state || "idle";
      syncState.textContent = status.state === "syncing" ? "Syncing…" : "";
    }
    if (syncError) {
      if (status.error) {
        syncError.hidden = false;
        syncError.textContent = "Last sync failed: " + status.error;
      } else {
        syncError.hidden = true;
        syncError.textContent = "";
      }
    }
  }

  function poll() {
    window.clearTimeout(pollTimer);
    fetch("/api/status", { headers: { Accept: "application/json" } })
      .then(function (res) { return res.json(); })
      .then(function (status) {
        paintStatus(status);
        if (status.state === "syncing") {
          pollTimer = window.setTimeout(poll, 700);
          return;
        }
        if (status.error) {
          setButton("error", "Try again");
        } else {
          setButton("ok", "Synced");
          window.setTimeout(function () { window.location.reload(); }, 450);
        }
      })
      .catch(function () {
        pollTimer = window.setTimeout(poll, 1500);
      });
  }

  function startSync() {
    if (!syncBtn || syncBtn.dataset.state === "syncing") return;

    window.clearTimeout(resetTimer);
    setButton("syncing", "Syncing…");

    fetch("/api/sync", {
      method: "POST",
      headers: { Accept: "application/json" }
    })
      .then(function (res) {
        if (res.status === 429) {
          setButton("error", "Wait a moment");
          resetTimer = window.setTimeout(function () { setButton("idle", "Sync library"); }, 2000);
          return null;
        }
        if (res.status === 403) {
          setButton("error", "Refused");
          resetTimer = window.setTimeout(function () { setButton("idle", "Sync library"); }, 2400);
          return null;
        }
        return res.json();
      })
      .then(function (body) {
        if (body) poll();
      })
      .catch(function () {
        setButton("error", "Offline");
        resetTimer = window.setTimeout(function () { setButton("idle", "Sync library"); }, 2400);
      });
  }

  if (syncBtn) syncBtn.addEventListener("click", startSync);

  /* ---------- boot ---------- */

  paintView();
  var storedSort = root.dataset.sort;
  root.dataset.sort = sortKey(); // drop stale localStorage keys before sorting
  if (root.dataset.sort !== storedSort) root.dataset.dir = "asc";
  root.dataset.dir = sortDir(); // "auto" -> a concrete direction so the caret renders
  markPressedKey();
  applySort();
  applyFilter();

  fetch("/api/status", { headers: { Accept: "application/json" } })
    .then(function (res) { return res.json(); })
    .then(function (status) {
      paintStatus(status);
      if (status.state === "syncing") {
        setButton("syncing", "Syncing…");
        poll();
      } else if (status.error) {
        setButton("error", "Try again");
      }
    })
    .catch(function () {});
})();
