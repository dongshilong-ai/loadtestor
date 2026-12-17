"use strict";

const state = {
  templates: [],
  mixes: [],
};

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

  addMixItemRow();
  await loadTemplates();
  await loadMixes();
}

document.addEventListener("DOMContentLoaded", init);