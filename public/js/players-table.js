/*
 * Pro Players search table.
 *
 * The page provides these elements:
 *   #players-body   <tbody> for the rows (5 columns)
 *   #pagination     <ul> for the page buttons
 *
 * Usage:
 *   const table = PlayersTable.init({
 *       params: () => new URLSearchParams(),   // filters for GET /api/players
 *       emptyMessage: 'No players found.',
 *       onRegions: (regions) => {},            // called with the region list
 *   });
 *   table.load(1);
 */
(function () {
  const COLS = 5;
  const ROLE_LABELS = { Bot: "ADC" };

  const esc = (str) => FL.esc(str);

  function init(options) {
    const opts = Object.assign(
      { params: () => new URLSearchParams(), emptyMessage: "No players found.", onRegions: null },
      options
    );
    const body = document.getElementById("players-body");
    const pagination = document.getElementById("pagination");

    function showState(text, isError) {
      body.innerHTML = `<tr><td colspan="${COLS}" class="state-cell${isError ? " is-error" : ""}">${esc(text)}</td></tr>`;
      pagination.innerHTML = "";
    }

    function renderPagination(page, totalPages) {
      if (totalPages <= 1) { pagination.innerHTML = ""; return; }
      const item = (label, target, disabled, active) => `
        <li class="page-item${disabled ? " disabled" : ""}${active ? " active" : ""}">
          <button type="button" class="page-link" data-page="${target}"
                  ${disabled ? "disabled" : ""} ${active ? 'aria-current="page"' : ""}>${label}</button>
        </li>`;
      let html = item("Previous", page - 1, page <= 1, false);
      for (let i = 1; i <= totalPages; i++) html += item(i, i, false, i === page);
      html += item("Next", page + 1, page >= totalPages, false);
      pagination.innerHTML = html;
    }

    async function load(page) {
      const params = new URLSearchParams(opts.params());
      params.set("page", page);
      try {
        const res = await fetch("/api/players?" + params.toString());
        const data = await res.json();
        if (!res.ok) { showState(data.error || "Error loading players.", true); return; }
        if (opts.onRegions) opts.onRegions(data.regions || []);

        if (!data.players.length) {
          if (page > 1 && data.total > 0) { load(page - 1); return; }
          showState(opts.emptyMessage, false);
          return;
        }
        body.innerHTML = data.players.map((p) => `
          <tr>
            <td>
              <div class="player-cell">
                ${p.image_url
                  ? `<img src="${esc(p.image_url)}" alt="" class="player-avatar" loading="lazy"
                          referrerpolicy="no-referrer" onerror="this.remove()">`
                  : ""}
                <strong>${esc(p.handle)}</strong>
              </div>
            </td>
            <td>${esc(p.team || "N/A")}</td>
            <td>${esc(ROLE_LABELS[p.role] || p.role || "N/A")}</td>
            <td>${esc(p.region || "N/A")}</td>
            <td class="fp-col">${p.kda === null ? "N/A" : p.kda.toFixed(2)}</td>
          </tr>`).join("");
        renderPagination(data.page, data.total_pages);
      } catch (err) {
        showState("Error loading players.", true);
      }
    }

    pagination.addEventListener("click", (e) => {
      const btn = e.target.closest("button[data-page]");
      if (btn && !btn.disabled) load(Number(btn.dataset.page));
    });

    return { load };
  }

  window.PlayersTable = { init };
})();
