/*
 * Shared leagues table, used by the Leagues search page and My Leagues.
 *
 * The page provides these elements:
 *   #leagues-body      <tbody> for the rows (7 columns)
 *   #pagination        <ul> for the page buttons
 *   #action-message    <div> for success / error feedback
 * The private-league password modal is injected here, so pages don't copy it.
 *
 * Usage:
 *   const table = LeaguesTable.init({
 *       params: () => new URLSearchParams(),   // extra query params for GET /api/leagues
 *       emptyMessage: 'No leagues found.',
 *   });
 *   table.load(1);   // load a page
 *   table.reload();  // reload the current page
 *
 * Requires Bootstrap's JS bundle and /js/layout.js (for FL.getCurrentUser).
 */
(function () {
  const COLS = 7;

  const MODAL_HTML = `
    <div class="modal fade modal-dark" id="join-modal" tabindex="-1" aria-labelledby="join-modal-title" aria-hidden="true">
      <div class="modal-dialog modal-dialog-centered">
        <form class="modal-content form-dark" id="join-form">
          <div class="modal-header">
            <h2 class="modal-title h5" id="join-modal-title">Join <span id="join-league-name"></span></h2>
            <button type="button" class="btn-close btn-close-white" data-bs-dismiss="modal" aria-label="Close"></button>
          </div>
          <div class="modal-body">
            <label for="join-password" class="form-label">This league is private. Enter its password.</label>
            <input type="password" class="form-control" id="join-password" maxlength="72" autocomplete="off" required>
            <div class="form-message is-error mt-2" id="join-error" role="alert"></div>
          </div>
          <div class="modal-footer">
            <button type="button" class="btn btn-outline-accent" data-bs-dismiss="modal">Cancel</button>
            <button type="submit" class="btn btn-accent">Join</button>
          </div>
        </form>
      </div>
    </div>`;

  function esc(str) {
    return String(str).replace(/[&<>"']/g, (c) => ({
      "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
    }[c]));
  }

  function startsIn(days, concluded) {
    if (concluded) return "Concluded";
    if (days === null || days === undefined) return "TBD";
    if (days <= 0) return "Already started";
    return `Starts in ${days} ${days === 1 ? "day" : "days"}`;
  }

  function joinButton(l) {
    if (l.joined) {
      // Owners must transfer or delete instead of leaving.
      return l.is_owner
        ? `<button type="button" class="btn btn-red btn-sm" disabled
                   title="Owners can't leave. Transfer ownership or delete the league.">Leave</button>`
        : `<button type="button" class="btn btn-red btn-sm" data-action="leave" data-id="${l.league_id}">Leave</button>`;
    }
    if (l.open_slots <= 0) {
      return `<button type="button" class="btn btn-accent btn-sm" disabled title="This league is full.">Full</button>`;
    }
    if (l.days_until !== null && l.days_until <= 0) {
      return `<button type="button" class="btn btn-accent btn-sm" disabled
                      title="This league has started and is closed to new players.">Join</button>`;
    }
    return `<button type="button" class="btn btn-accent btn-sm" data-action="join"
                    data-id="${l.league_id}" data-private="${l.privacy === "Private"}"
                    data-name="${esc(l.name)}">Join</button>`;
  }

  function init(options) {
    const opts = Object.assign(
      { params: () => new URLSearchParams(), emptyMessage: "No leagues found." },
      options
    );

    const body = document.getElementById("leagues-body");
    const pagination = document.getElementById("pagination");
    const message = document.getElementById("action-message");

    document.body.insertAdjacentHTML("beforeend", MODAL_HTML);
    const modalEl = document.getElementById("join-modal");
    const joinForm = document.getElementById("join-form");

    let currentPage = 1;
    let pendingJoin = null; // { id, name } while the password modal is open

    function setMessage(text, kind) {
      message.textContent = text;
      message.className = "form-message mb-2" + (kind ? " is-" + kind : "");
    }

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
      currentPage = page;
      const params = new URLSearchParams(opts.params());
      params.set("page", page);
      try {
        const res = await fetch("/api/leagues?" + params.toString());
        const data = await res.json();
        if (!res.ok) { showState(data.error || "Error loading leagues.", true); return; }

        if (!data.leagues.length) {
          // The last league on the final page may have just been left.
          if (page > 1 && data.total > 0) { load(page - 1); return; }
          showState(opts.emptyMessage, false);
          return;
        }
        body.innerHTML = data.leagues.map((l) => `
          <tr>
            <td>${l.league_id}</td>
            <td><strong>${esc(l.name)}</strong></td>
            <td>${esc(l.privacy)}</td>
            <td>${esc(l.owner)}</td>
            <td>${l.open_slots > 0 ? l.open_slots : "Full"}</td>
            <td>${startsIn(l.days_until, l.concluded)}</td>
            <td>
              <div class="d-flex gap-2">
                <a class="btn btn-outline-accent btn-sm" href="/league?id=${l.league_id}">View</a>
                ${joinButton(l)}
              </div>
            </td>
          </tr>`).join("");
        renderPagination(data.page, data.total_pages);
      } catch (err) {
        showState("Error loading leagues.", true);
      }
    }

    // POST to a join/leave endpoint; returns { ok, error }.
    async function membershipRequest(id, action, payload) {
      const res = await fetch(`/api/leagues/${id}/${action}`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(payload || {}),
      });
      const data = await res.json().catch(() => ({}));
      return { ok: res.ok, error: data.error || "Something went wrong." };
    }

    async function handleMembership(btn) {
      const user = await FL.getCurrentUser();
      if (!user) { window.location.href = "/login"; return; }
      setMessage("", "");

      if (btn.dataset.action === "join" && btn.dataset.private === "true") {
        pendingJoin = { id: btn.dataset.id, name: btn.dataset.name };
        document.getElementById("join-league-name").textContent = btn.dataset.name;
        document.getElementById("join-password").value = "";
        document.getElementById("join-error").textContent = "";
        bootstrap.Modal.getOrCreateInstance(modalEl).show();
        return;
      }

      btn.disabled = true;
      const r = await membershipRequest(btn.dataset.id, btn.dataset.action);
      if (r.ok) {
        setMessage(btn.dataset.action === "join" ? "You joined the league." : "You left the league.", "success");
      } else {
        setMessage(r.error, "error");
      }
      load(currentPage);
    }

    joinForm.addEventListener("submit", async (e) => {
      e.preventDefault();
      if (!pendingJoin) return;
      const errEl = document.getElementById("join-error");
      errEl.textContent = "";
      const r = await membershipRequest(pendingJoin.id, "join", {
        password: document.getElementById("join-password").value,
      });
      if (!r.ok) { errEl.textContent = r.error; return; }
      bootstrap.Modal.getOrCreateInstance(modalEl).hide();
      pendingJoin = null;
      setMessage("You joined the league.", "success");
      load(currentPage);
    });
    modalEl.addEventListener("shown.bs.modal", () => document.getElementById("join-password").focus());

    pagination.addEventListener("click", (e) => {
      const btn = e.target.closest("button[data-page]");
      if (btn && !btn.disabled) load(Number(btn.dataset.page));
    });
    body.addEventListener("click", (e) => {
      const btn = e.target.closest("button[data-action]");
      if (btn && !btn.disabled) handleMembership(btn);
    });

    return { load, reload: () => load(currentPage) };
  }

  window.LeaguesTable = { init };
})();
