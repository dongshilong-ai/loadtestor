"use strict";

const state = {
  templates: [],
  mixes: [],
  runs: [],
  selectedRunID: "",
  pollTimer: null,
};

const POLL_MS = 2000;
const POLL_STATES = new Set(["RUNNING", "PARSING"]);

async function api(method, path, body) {
  const opts = { method, headers: {} };
  if (body !== undefined) {
    opts.headers["Content-Type"] = "application/json";
    opts.body = JSON.stringify(body);
  }
  const res = await fetch(path, opts);
  const text = await res.text();
  let data = null;
  if (text) {
    try {
      data = JSON.parse(text);
    } catch {
      data = { error: text };
    }
  }
  if (!res.ok) {
    const msg = (data && data.error) || res.status + " " + res.statusText;
    throw new Error(msg);
  }
  return data;
}

function show(el, message, isError) {
  el.textContent = message;
  el.hidden = false;
  el.className = isError ? "error" : "ok";
}

function clear(el) {
  el.textContent = "";
  el.hidden = true;
}

function showError(el, err) {
  show(el, err && err.message ? err.message : String(err), true);
}

function showSample(text) {
  return text.replace(/\x01/g, "|");
}

// --- Templates -----------------------------------------------------------

async function loadTemplates() {
  const errEl = document.getElementById("templates-error");
  clear(errEl);
  try {
    state.templates = (await api("GET", "/api/v1/templates")) || [];
    renderTemplates();
    renderRulesTemplateOptions();
    renderMixItemOptions();
  } catch (err) {
    showError(errEl, err);
  }
}

function renderTemplates() {
  const list = document.getElementById("templates-list");
  list.textContent = "";
  if (state.templates.length === 0) {
    const li = document.createElement("li");
    li.textContent = "No templates yet.";
    list.appendChild(li);
    return;
  }
  for (const t of state.templates) {
    const li = document.createElement("li");

    const row = document.createElement("div");
    row.className = "row";

    const info = document.createElement("div");
    const name = document.createElement("strong");
    name.textContent = t.name;
    const meta = document.createElement("div");
    meta.className = "meta";
    meta.textContent = t.protocol + " · " + t.id;
    info.appendChild(name);
    info.appendChild(meta);

    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "secondary";
    btn.textContent = "Validate";
    btn.addEventListener("click", () => validateTemplate(t.id, li));

    row.appendChild(info);
    row.appendChild(btn);
    li.appendChild(row);
    list.appendChild(li);
  }
}

async function validateTemplate(id, li) {
  const existing = li.querySelector(".sample");
  if (existing) existing.remove();
  const out = document.createElement("div");
  out.className = "sample";
  li.appendChild(out);
  try {
    const res = await api("POST", "/api/v1/templates/" + id + "/validate");
    out.textContent = "Sample: " + showSample(res.sample || "");
    out.style.color = "";
  } catch (err) {
    out.textContent = "Error: " + (err && err.message ? err.message : String(err));
    out.style.color = "var(--error)";
  }
}

async function onCreateTemplate(ev) {
  ev.preventDefault();
  const form = ev.currentTarget;
  const errEl = document.getElementById("template-form-error");
  const okEl = document.getElementById("template-form-ok");
  clear(errEl);
  clear(okEl);
  const payload = {
    name: form.name.value.trim(),
    protocol: form.protocol.value,
    body: form.body.value,
  };
  try {
    await api("POST", "/api/v1/templates", payload);
    form.reset();
    show(okEl, "Template created.", false);
    await loadTemplates();
  } catch (err) {
    showError(errEl, err);
  }
}

// --- Rules ---------------------------------------------------------------

function renderRulesTemplateOptions() {
  const select = document.getElementById("rules-template");
  const current = select.value;
  select.textContent = "";
  for (const t of state.templates) {
    const opt = document.createElement("option");
    opt.value = t.id;
    opt.textContent = t.name + " (" + t.protocol + ")";
    select.appendChild(opt);
  }
  if (current && state.templates.some((t) => t.id === current)) {
    select.value = current;
  }
}

async function loadRules() {
  const errEl = document.getElementById("rules-error");
  const list = document.getElementById("rules-list");
  clear(errEl);
  list.textContent = "";
  const templateID = document.getElementById("rules-template").value;
  if (!templateID) {
    list.appendChild(emptyItem("Select a template to view its rules."));
    return;
  }
  try {
    const rules = (await api("GET", "/api/v1/templates/" + templateID + "/rules")) || [];
    if (rules.length === 0) {
      list.appendChild(emptyItem("No rules for this template."));
      return;
    }
    for (const r of rules) {
      const li = document.createElement("li");
      const title = document.createElement("strong");
      title.textContent = r.field + " · " + r.type;
      const meta = document.createElement("div");
      meta.className = "meta";
      meta.textContent = JSON.stringify(r.params || {});
      li.appendChild(title);
      li.appendChild(meta);
      list.appendChild(li);
    }
  } catch (err) {
    showError(errEl, err);
  }
}

async function onCreateRule(ev) {
  ev.preventDefault();
  const form = ev.currentTarget;
  const errEl = document.getElementById("rule-form-error");
  const okEl = document.getElementById("rule-form-ok");
  clear(errEl);
  clear(okEl);
  const templateID = document.getElementById("rules-template").value;
  if (!templateID) {
    show(errEl, "Select a template first.", true);
    return;
  }
  let params = {};
  const raw = form.params.value.trim();
  if (raw) {
    try {
      params = JSON.parse(raw);
    } catch {
      show(errEl, "Params must be valid JSON.", true);
      return;
    }
  }
  const payload = {
    template_id: templateID,
    field: form.field.value.trim(),
    type: form.type.value,
    params: params,
  };
  try {
    await api("POST", "/api/v1/rules", payload);
    form.field.value = "";
    show(okEl, "Rule added.", false);
    await loadRules();
  } catch (err) {
    showError(errEl, err);
  }
}

// --- Mixes ---------------------------------------------------------------

function renderMixItemOptions() {
  document.querySelectorAll("#mix-items select").forEach((select) => {
    const current = select.value;
    select.textContent = "";
    for (const t of state.templates) {
      const opt = document.createElement("option");
      opt.value = t.id;
      opt.textContent = t.name + " (" + t.protocol + ")";
      select.appendChild(opt);
    }
    if (current) select.value = current;
  });
}

function addMixItemRow() {
  const container = document.getElementById("mix-items");
  const row = document.createElement("div");
  row.className = "mix-item";

  const tLabel = document.createElement("label");
  tLabel.textContent = "Template";
  const select = document.createElement("select");
  for (const t of state.templates) {
    const opt = document.createElement("option");
    opt.value = t.id;
    opt.textContent = t.name + " (" + t.protocol + ")";
    select.appendChild(opt);
  }
  tLabel.appendChild(select);

  const wLabel = document.createElement("label");
  wLabel.textContent = "Weight";
  const weight = document.createElement("input");
  weight.type = "number";
  weight.min = "0";
  weight.step = "any";
  weight.value = "1";
  wLabel.appendChild(weight);

  const remove = document.createElement("button");
  remove.type = "button";
  remove.className = "secondary";
  remove.textContent = "Remove";
  remove.addEventListener("click", () => {
    row.remove();
    if (container.children.length === 0) addMixItemRow();
  });

  row.appendChild(tLabel);
  row.appendChild(wLabel);
  row.appendChild(remove);
  container.appendChild(row);
}

async function loadMixes() {
  const errEl = document.getElementById("mixes-error");
  const list = document.getElementById("mixes-list");
  clear(errEl);
  list.textContent = "";
  try {
    state.mixes = (await api("GET", "/api/v1/mixes")) || [];
    renderRunMixOptions();
    if (state.mixes.length === 0) {
      list.appendChild(emptyItem("No mixes yet."));
      return;
    }
    const names = new Map(state.templates.map((t) => [t.id, t.name]));
    for (const m of state.mixes) {
      const li = document.createElement("li");
      const title = document.createElement("strong");
      title.textContent = m.name;
      const meta = document.createElement("div");
      meta.className = "meta";
      const items = (m.items || []).map(
        (it) => (names.get(it.template_id) || it.template_id) + ": " + it.weight
      );
      meta.textContent = items.join(", ") || "(no items)";
      li.appendChild(title);
      li.appendChild(meta);
      list.appendChild(li);
    }
  } catch (err) {
    showError(errEl, err);
  }
}

async function onCreateMix(ev) {
  ev.preventDefault();
  const form = ev.currentTarget;
  const errEl = document.getElementById("mix-form-error");
  const okEl = document.getElementById("mix-form-ok");
  clear(errEl);
  clear(okEl);

  const rows = document.querySelectorAll("#mix-items .mix-item");
  const items = [];
  for (const row of rows) {
    const select = row.querySelector("select");
    const weight = row.querySelector('input[type="number"]');
    if (!select || !select.value) continue;
    items.push({ template_id: select.value, weight: Number(weight.value) || 0 });
  }
  if (items.length === 0) {
    show(errEl, "Add at least one template row.", true);
    return;
  }

  const payload = { name: form.name.value.trim(), items: items };
  try {
    await api("POST", "/api/v1/mixes", payload);
    form.reset();
    document.getElementById("mix-items").textContent = "";
    addMixItemRow();
    show(okEl, "Mix created.", false);
    await loadMixes();
  } catch (err) {
    showError(errEl, err);
  }
}

// --- Runs ----------------------------------------------------------------

function parseEndpoints(raw) {
  return raw
    .split(/[\n,]+/)
    .map((s) => s.trim())
    .filter((s) => s !== "");
}

function shortID(id) {
  return id ? id.slice(0, 8) : "";
}

function buildTable(columns, rows) {
  const table = document.createElement("table");
  table.className = "data-table";

  const thead = document.createElement("thead");
  const headRow = document.createElement("tr");
  for (const col of columns) {
    const th = document.createElement("th");
    th.textContent = col.label;
    headRow.appendChild(th);
  }
  thead.appendChild(headRow);
  table.appendChild(thead);

  const tbody = document.createElement("tbody");
  for (const row of rows) {
    const tr = document.createElement("tr");
    for (const col of columns) {
      const td = document.createElement("td");
      const value = col.render ? col.render(row) : row[col.key];
      if (value instanceof Node) {
        td.appendChild(value);
      } else {
        td.textContent = value === undefined || value === null ? "" : String(value);
      }
      tr.appendChild(td);
    }
    tbody.appendChild(tr);
  }
  table.appendChild(tbody);
  return table;
}

function renderRunMixOptions() {
  const select = document.getElementById("run-mix");
  if (!select) return;
  const current = select.value;
  select.textContent = "";
  const none = document.createElement("option");
  none.value = "";
  none.textContent = "none (no mix)";
  select.appendChild(none);
  for (const m of state.mixes) {
    const opt = document.createElement("option");
    opt.value = m.id;
    opt.textContent = m.name;
    select.appendChild(opt);
  }
  if (current && state.mixes.some((m) => m.id === current)) {
    select.value = current;
  }
}

async function onPreviewPlan(ev) {
  ev.preventDefault();
  const form = ev.currentTarget;
  const errEl = document.getElementById("plan-error");
  const summaryEl = document.getElementById("plan-summary");
  const resultEl = document.getElementById("plan-result");
  clear(errEl);
  summaryEl.textContent = "";
  resultEl.textContent = "";

  const payload = {
    target_rate: Number(form.target_rate.value),
    duration_sec: Number(form.duration_sec.value),
    worker_count: Number(form.worker_count.value),
    seed: Number(form.seed.value),
  };
  try {
    const plan = await api("POST", "/api/v1/runs/plan", payload);
    summaryEl.textContent =
      "Total " + plan.total + " messages across " + plan.worker_count + " worker(s).";
    resultEl.appendChild(
      buildTable(
        [
          { label: "id", key: "id" },
          { label: "start_index", key: "start_index" },
          { label: "count", key: "count" },
          { label: "rate", key: "rate" },
          { label: "seed", key: "seed" },
        ],
        plan.shards || []
      )
    );
  } catch (err) {
    showError(errEl, err);
  }
}

async function onLaunchRun(ev) {
  ev.preventDefault();
  const form = ev.currentTarget;
  const errEl = document.getElementById("run-form-error");
  const okEl = document.getElementById("run-form-ok");
  clear(errEl);
  clear(okEl);

  const payload = {
    name: form.name.value.trim(),
    target_rate: Number(form.target_rate.value),
    duration_sec: Number(form.duration_sec.value),
    worker_count: Number(form.worker_count.value),
    endpoints: parseEndpoints(form.endpoints.value),
    seed: Number(form.seed.value),
  };
  const mixID = document.getElementById("run-mix").value;
  if (mixID) payload.mix_id = mixID;

  try {
    const res = await api("POST", "/api/v1/runs", payload);
    const run = (res && res.run) || {};
    let msg = "Run " + shortID(run.id) + " (" + run.id + ") state " + run.state;
    if (res && res.job) msg += ", job " + res.job;
    show(okEl, msg, false);
    await loadRuns();
    await selectRun(run.id);
  } catch (err) {
    showError(errEl, err);
  }
}

async function loadRuns() {
  const errEl = document.getElementById("runs-error");
  clear(errEl);
  try {
    state.runs = (await api("GET", "/api/v1/runs")) || [];
    renderRuns();
  } catch (err) {
    showError(errEl, err);
  }
}

function renderRuns() {
  const container = document.getElementById("runs-list");
  container.textContent = "";
  if (state.runs.length === 0) {
    const p = document.createElement("p");
    p.className = "meta";
    p.textContent = "No runs yet.";
    container.appendChild(p);
    return;
  }

  const table = buildTable(
    [
      { label: "id", render: (r) => shortID(r.id) },
      { label: "name", key: "name" },
      { label: "state", key: "state" },
      { label: "target_rate", key: "target_rate" },
      { label: "duration_sec", key: "duration_sec" },
      { label: "worker_count", key: "worker_count" },
      { label: "seed", key: "seed" },
      {
        label: "",
        render: (r) => {
          const btn = document.createElement("button");
          btn.type = "button";
          btn.className = "secondary";
          btn.textContent = "Select";
          btn.addEventListener("click", (ev) => {
            ev.stopPropagation();
            selectRun(r.id);
          });
          return btn;
        },
      },
    ],
    state.runs
  );

  const bodyRows = table.querySelectorAll("tbody tr");
  bodyRows.forEach((tr, i) => {
    const run = state.runs[i];
    tr.classList.add("clickable");
    if (run.id === state.selectedRunID) tr.classList.add("selected");
    tr.addEventListener("click", () => selectRun(run.id));
  });

  container.appendChild(table);
}

function stopPolling() {
  if (state.pollTimer !== null) {
    clearTimeout(state.pollTimer);
    state.pollTimer = null;
  }
}

async function selectRun(id) {
  if (!id) return;
  stopPolling();
  state.selectedRunID = id;
  renderRuns();
  document.getElementById("stop-run").disabled = false;
  clear(document.getElementById("status-error"));
  await loadStatus();
}

async function loadStatus() {
  const id = state.selectedRunID;
  if (!id) return;
  const errEl = document.getElementById("status-error");
  clear(errEl);
  try {
    const st = await api("GET", "/api/v1/runs/" + id + "/status");
    if (state.selectedRunID !== id) return;
    renderStatus(st);
    await loadEvents();
    if (POLL_STATES.has(st.state)) {
      stopPolling();
      state.pollTimer = setTimeout(loadStatus, POLL_MS);
    } else {
      stopPolling();
    }
  } catch (err) {
    if (state.selectedRunID !== id) return;
    showError(errEl, err);
    stopPolling();
  }
}

function formatEventTime(ts) {
  if (!ts) return "";
  const date = new Date(ts);
  if (isNaN(date.getTime())) return String(ts);
  return date.toLocaleTimeString();
}

async function loadEvents() {
  const id = state.selectedRunID;
  if (!id) return;
  const errEl = document.getElementById("events-error");
  clear(errEl);
  try {
    const events = (await api("GET", "/api/v1/runs/" + id + "/events?limit=50")) || [];
    if (state.selectedRunID !== id) return;
    renderEvents(events);
  } catch (err) {
    if (state.selectedRunID !== id) return;
    showError(errEl, err);
  }
}

function renderEvents(events) {
  const container = document.getElementById("events-list");
  container.textContent = "";
  if (events.length === 0) {
    const p = document.createElement("p");
    p.className = "meta";
    p.textContent = "no events yet";
    container.appendChild(p);
    return;
  }
  container.appendChild(
    buildTable(
      [
        { label: "time", render: (e) => formatEventTime(e.ts) },
        { label: "level", key: "level" },
        { label: "message", key: "message" },
      ],
      events
    )
  );
}

function renderStatus(st) {
  document.getElementById("status-summary").textContent =
    "State " + st.state + " · total messages " + st.total_messages;
  const container = document.getElementById("status-shards");
  container.textContent = "";
  container.appendChild(
    buildTable(
      [
        { label: "id", key: "id" },
        { label: "start_index", key: "start_index" },
        { label: "count", key: "count" },
        { label: "rate", key: "rate" },
        { label: "state", key: "state" },
      ],
      st.shards || []
    )
  );
}

async function onStopRun() {
  const id = state.selectedRunID;
  if (!id) return;
  const errEl = document.getElementById("status-error");
  clear(errEl);
  try {
    await api("POST", "/api/v1/runs/" + id + "/stop");
    await loadStatus();
    await loadRuns();
  } catch (err) {
    showError(errEl, err);
  }
}

// --- Helpers / wiring ----------------------------------------------------

function emptyItem(text) {
  const li = document.createElement("li");
  li.textContent = text;
  return li;
}

async function init() {
  document.getElementById("refresh-templates").addEventListener("click", loadTemplates);
  document.getElementById("template-form").addEventListener("submit", onCreateTemplate);
  document.getElementById("refresh-rules").addEventListener("click", loadRules);
  document.getElementById("rules-template").addEventListener("change", loadRules);
  document.getElementById("rule-form").addEventListener("submit", onCreateRule);
  document.getElementById("refresh-mixes").addEventListener("click", loadMixes);
  document.getElementById("add-mix-item").addEventListener("click", addMixItemRow);
  document.getElementById("mix-form").addEventListener("submit", onCreateMix);
  document.getElementById("plan-form").addEventListener("submit", onPreviewPlan);
  document.getElementById("run-form").addEventListener("submit", onLaunchRun);
  document.getElementById("refresh-runs").addEventListener("click", loadRuns);
  document.getElementById("stop-run").addEventListener("click", onStopRun);

  addMixItemRow();
  renderRunMixOptions();
  await loadTemplates();
  await loadMixes();
  await loadRuns();
}

document.addEventListener("DOMContentLoaded", init);