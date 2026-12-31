const backend = () => window.go?.storyauthor?.Window;
const state = { document: null, selectedLocation: "", view: "scene", validationTimer: null, validationGeneration: 0, dirty: false, ratingSystems: [] };
const byId = id => document.getElementById(id);
const storyEditor = byId("storyEditor");

const text = (value, label, wide = false, multiline = false) => ({
  type: multiline ? "textarea" : "text",
  label,
  wide,
  default: value
});
const stringArray = label => ({ type: "array", label, item: text("", "Value") });
const objectSchema = (label, fields) => ({ type: "object", label, fields });
const profileSchema = objectSchema("Presentation profile", [
  text("", "ID"), text("", "Label"), text("", "Narration intensity"),
  text("", "Voice style"), text("", "Visual style"),
  text("", "Author guidance", true, true)
]);
const checkSchema = objectSchema("Skill check", [
  text("", "Rule ID"), { type: "array", label: "Dice sides", item: { type: "number", label: "Sides", default: 20 } },
  { type: "select", label: "Roll selection", key: "selection", options: ["sum", "highest", "lowest"], default: "highest" },
  { type: "number", label: "Target", default: 10 },
  { type: "select", label: "Comparison", key: "operator", options: ["gte", "gt", "eq", "lte", "lt"], default: "gte" },
  { type: "select", label: "Roll visibility", key: "disclosure", options: ["public", "hidden"], default: "public" },
  { type: "array", label: "Modifiers", item: objectSchema("Modifier", [text("", "Source"), { type: "number", label: "Value", default: 0 }]) }
]);
const itemUseSchema = objectSchema("Item use", [
  { ...text("", "Inventory item ID"), key: "item" }, { ...text("", "Success outcome", true, true), key: "outcome" },
  { type: "optional", label: "Skill check", key: "check", schema: checkSchema },
  { ...text("", "Failure outcome", true, true), key: "failure_outcome" }, text("", "Event ID"),
  { type: "boolean", label: "Consume item", key: "consume", default: false },
  text("", "Journal fact", true, true), text("", "Quest flag"),
  { ...stringArray("Required quest flags"), key: "required_quest_flags" }
]);
const storyEventSchema = objectSchema("One-time event rewards", [
  { ...stringArray("Item IDs to grant"), key: "grant_items" }
]);
const puzzleSchema = objectSchema("Engine-checked puzzle", [
  text("", "ID"), text("", "Prompt", true, true),
  { ...stringArray("Choices (optional)"), key: "choices" },
  { ...stringArray("Accepted answers"), key: "accepted_answers" },
  text("", "Success outcome", true, true), text("", "Failure outcome", true, true),
  text("", "Quest flag"), text("", "Journal fact", true, true), text("", "Event ID"),
  { type: "number", label: "Attempt limit (0 means unlimited)", key: "attempt_limit", default: 0 },
  text("", "Hint", true, true),
  { type: "select", label: "Hint trigger", key: "hint_trigger", options: ["", "request", "after_attempts"], default: "" },
  { type: "number", label: "Failures before automatic hint", key: "hint_after", default: 0 },
  { type: "number", label: "Failures before closing an exit", key: "close_after", default: 0 },
  { type: "optional", label: "Exit to permanently close", key: "close_exit", schema: objectSchema("Exit", [text("", "Location"), text("", "Direction")]) }
]);
const entitySchema = objectSchema("Character or object", [
  text("", "ID"), text("", "Name"),
  { type: "boolean", label: "Visible in scene", key: "visible", default: true },
  text("", "Description", true, true),
  { ...text("", "Item ID to pick up"), key: "pickup_item" },
  { ...text("", "Event ID when picked up"), key: "pickup_event_id" },
  { type: "array", label: "Dialogue", item: objectSchema("Dialogue line", [text("", "Topic"), text("", "Response", true, true)]) },
  { type: "array", label: "Item uses", item: itemUseSchema }
]);
const locationSchema = objectSchema("Scene", [
  text("", "Name"), text("", "Description", true, true), text("", "Event ID"),
  { type: "map", label: "Choices / exits", key: "exits", value: text("", "Destination scene ID") },
  { type: "map", label: "Exit requirements", key: "exit_requirements", value: stringArray("Required quest flags") },
  { ...stringArray("Image asset paths"), key: "asset_paths" },
  { type: "array", label: "Characters and objects", key: "entities", item: entitySchema },
  { type: "array", label: "Engine-checked puzzles", key: "puzzles", item: puzzleSchema },
  { type: "array", label: "Spatial relations", item: objectSchema("Spatial relation", [text("", "Subject ID"), text("", "Relation"), text("", "Object ID")]) },
  { type: "array", label: "Available perspectives", item: objectSchema("Perspective", [text("", "ID"), text("", "Label"), text("", "Description", true, true)]) }
]);
const storySchema = objectSchema("Story data", [
  { type: "map", label: "Locations", hidden: true },
  { ...text("", "Starting scene ID"), key: "start_location" },
  { ...stringArray("Starting inventory"), key: "inventory" },
  { ...objectSchema("Player character", [
    text("", "Name"),
    { type: "map", label: "Attributes", value: { type: "number", label: "Score", default: 0 } },
    stringArray("Status")
  ]), key: "character" },
  { ...stringArray("Starting journal"), key: "journal" },
  { type: "map", label: "Quest flags", key: "quest_flags", value: { type: "boolean", label: "Starting value", default: false } },
  { type: "map", label: "Story events (item grants run once per game)", key: "events", value: storyEventSchema },
  { type: "array", label: "Presentation profiles", key: "presentation_profiles", item: profileSchema },
  text("", "Default presentation profile ID"),
  { type: "boolean", label: "Allow profile selection", key: "allow_presentation_profile_selection", default: false },
  { type: "array", label: "Presentation profile transitions", key: "presentation_profile_transitions", item: objectSchema("Transition", [text("", "Event ID"), text("", "Profile ID")]) }
]);
const metadataSchema = objectSchema("Story details", [
  text("", "Title"), text("", "Author"), text("", "Language"),
  text("", "Story version"), text("", "Minimum game version"),
  text("", "Source", true), text("", "Attribution", true, true), text("", "License")
]);

function esc(value) {
  return String(value ?? "").replace(/[&<>"']/g, char => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;"
  })[char]);
}

function getAt(root, path) {
  return path.reduce((value, part) => value?.[part], root);
}

function setAt(root, path, value) {
  const parent = getAt(root, path.slice(0, -1));
  if (parent) Object.defineProperty(parent, path[path.length - 1], {
    value,
    configurable: true,
    enumerable: true,
    writable: true
  });
}

function defaultFor(schema) {
  if (schema.type === "object") {
    const result = {};
    for (const field of schema.fields) {
      const key = field.key ?? toSnake(field.label);
      if (field.type === "array") result[key] = [];
      else if (field.type === "map") result[key] = {};
      else if (field.type === "boolean") result[key] = field.default ?? false;
      else if (field.type === "number") result[key] = field.default ?? 0;
      else if (field.type === "optional") result[key] = null;
      else if (field.type === "object") result[key] = defaultFor(field);
      else result[key] = field.default ?? "";
    }
    return result;
  }
  if (schema.type === "array") return [];
  if (schema.type === "map") return {};
  if (schema.type === "boolean") return false;
  if (schema.type === "number") return schema.default ?? 0;
  if (schema.type === "select") return schema.default ?? schema.options[0];
  if (schema.type === "optional") return null;
  return schema.default ?? "";
}

function normalizeDocument(doc) {
  if (!doc?.manifest || !doc?.story) throw new Error("The story package is incomplete.");
  doc.assets ??= [];
  doc.story.locations ??= {};
  doc.story.inventory ??= [];
  doc.story.journal ??= [];
  doc.story.quest_flags ??= {};
  doc.story.events ??= {};
  doc.story.character ??= {};
  doc.story.presentation_profiles ??= [];
  doc.story.presentation_profile_transitions ??= [];
  for (const location of Object.values(doc.story.locations)) {
    location.exits ??= {};
    location.exit_requirements ??= {};
    location.asset_paths ??= [];
    location.entities ??= [];
    location.spatial_relations ??= [];
    location.available_perspectives ??= [];
  }
  doc.manifest.title = doc.story.title;
  doc.manifest.story_version = doc.story.version;
  doc.manifest.story_id = doc.story.id;
  return doc;
}

function setMessage(message, isError = false) {
  const element = byId("message");
  element.textContent = message || "";
  element.classList.toggle("error", isError);
}

function pathAttr(path) {
  return `data-path="${esc(JSON.stringify(path))}"`;
}

function renderField(schema, value, path, wide = schema.wide) {
  if (schema.hidden) return "";
  const classes = `field${wide ? " wide" : ""}`;
  if (schema.type === "object") {
    const content = schema.fields.map(field =>
        renderField(
          { ...field, key: field.key ?? toSnake(field.label) },
          value?.[field.key ?? toSnake(field.label)],
          [...path, field.key ?? toSnake(field.label)],
          field.wide || schema.fields.length === 1
        )
      ).join("");
    return `<section class="section wide"><div class="section-heading"><h3>${esc(schema.label)}</h3></div><div class="field-grid">${content}</div></section>`;
  }
  if (schema.type === "array") {
    const items = Array.isArray(value) ? value : [];
    return `<section class="section wide"><div class="section-heading"><h3>${esc(schema.label)}</h3><button type="button" class="add-button" data-action="array-add" ${pathAttr(path)}>Add</button></div>
      ${items.map((item, index) => `<div class="record"><div class="record-heading"><strong>${esc(schema.item.label || schema.label)} ${index + 1}</strong><button class="remove-button" type="button" data-action="array-remove" data-index="${index}" ${pathAttr(path)}>Remove</button></div>${renderField(schema.item, item, [...path, index], true)}</div>`).join("")}</section>`;
  }
  if (schema.type === "map") {
    const entries = value && typeof value === "object" ? Object.entries(value) : [];
    return `<section class="section wide"><div class="section-heading"><h3>${esc(schema.label)}</h3><button type="button" class="add-button" data-action="map-add" ${pathAttr(path)}>Add</button></div>
      ${entries.map(([key, item]) => `<div class="record"><div class="record-heading"><input aria-label="${esc(schema.label)} key" type="text" value="${esc(key)}" data-map-key="${esc(key)}" ${pathAttr(path)}><button class="remove-button" type="button" data-action="map-remove" data-key="${esc(key)}" ${pathAttr(path)}>Remove</button></div>${renderField(schema.value, item, [...path, key], true)}</div>`).join("")}</section>`;
  }
  if (schema.type === "optional") {
    if (!value) return `<section class="section wide"><div class="section-heading"><h3>${esc(schema.label)}</h3><button type="button" data-action="optional-add" ${pathAttr(path)}>Add</button></div></section>`;
    return `<section class="section wide"><div class="section-heading"><h3>${esc(schema.label)}</h3><button type="button" data-action="optional-remove" ${pathAttr(path)}>Remove</button></div>${renderField(schema.schema, value, path, true)}</section>`;
  }
  if (schema.type === "boolean") {
    return `<div class="${classes}"><label class="check-field"><input type="checkbox" ${value ? "checked" : ""} ${pathAttr(path)}><span>${esc(schema.label)}</span></label></div>`;
  }
  if (schema.type === "select") {
    return `<div class="${classes}"><label>${esc(schema.label)}<select ${pathAttr(path)}>${schema.options.map(option => `<option value="${esc(option)}" ${value === option ? "selected" : ""}>${esc(option)}</option>`).join("")}</select></label></div>`;
  }
  if (schema.type === "number") {
    return `<div class="${classes}"><label>${esc(schema.label)}<input type="number" value="${Number(value ?? schema.default ?? 0)}" ${pathAttr(path)}></label></div>`;
  }
  const tag = schema.type === "textarea" ? "textarea" : "input";
  const control = tag === "textarea"
    ? `<textarea ${pathAttr(path)}>${esc(value)}</textarea>`
    : `<input type="text" value="${esc(value)}" ${pathAttr(path)}>`;
  return `<div class="${classes}"><label>${esc(schema.label)}${control}</label></div>`;
}

function locations() {
  return state.document?.story?.locations || {};
}

function layoutMap(ids, nodeW, nodeH, gapX, gapY, pad) {
  const exitsOf = id => Object.values(locations()[id].exits || {}).filter(target => locations()[target]);
  const depth = new Map();
  const roots = [state.document.story.start_location, ...ids].filter(id => locations()[id]);
  for (const root of roots) {
    if (depth.has(root)) continue;
    const base = depth.size ? Math.max(...depth.values()) + 1 : 0;
    depth.set(root, base);
    const queue = [root];
    while (queue.length) {
      const id = queue.shift();
      for (const target of exitsOf(id)) {
        if (!depth.has(target)) { depth.set(target, depth.get(id) + 1); queue.push(target); }
      }
    }
  }
  const layers = new Map();
  for (const id of ids) {
    const layer = depth.get(id) ?? 0;
    if (!layers.has(layer)) layers.set(layer, []);
    layers.get(layer).push(id);
  }
  const positions = new Map();
  let maxRows = 1;
  const layerKeys = [...layers.keys()].sort((a, b) => a - b);
  layerKeys.forEach((layer, column) => {
    layers.get(layer).forEach((id, row) => {
      positions.set(id, { x: pad + column * gapX, y: pad + row * gapY });
      maxRows = Math.max(maxRows, row + 1);
    });
  });
  return { positions, width: pad * 2 + (layerKeys.length - 1) * gapX + nodeW, height: pad * 2 + (maxRows - 1) * gapY + nodeH };
}

function renderMap() {
  const svg = byId("storyMap");
  const ids = Object.keys(locations()).sort();
  const nodeW = 190, nodeH = 56, gapX = 290, gapY = 88, pad = 30;
  const { positions, width, height } = layoutMap(ids, nodeW, nodeH, gapX, gapY, pad);
  svg.setAttribute("viewBox", `0 0 ${width} ${height}`);
  svg.style.width = `${width}px`;
  svg.style.height = `${height}px`;
  const selected = state.view === "scene" ? state.selectedLocation : "";
  const linked = new Set();
  const edges = [], activeEdges = [];
  for (const id of ids) {
    for (const [direction, target] of Object.entries(locations()[id].exits || {})) {
      if (!positions.has(target)) continue;
      const from = positions.get(id), to = positions.get(target);
      const forward = to.x >= from.x;
      const x1 = from.x + (forward ? nodeW : 0), y1 = from.y + nodeH / 2;
      const x2 = to.x + (forward ? 0 : nodeW), y2 = to.y + nodeH / 2;
      const bend = Math.max(40, Math.abs(x2 - x1) / 2);
      const dir = forward ? 1 : -1;
      const d = `M${x1},${y1} C${x1 + bend * dir},${y1} ${x2 - bend * dir},${y2} ${x2},${y2}`;
      const active = selected && (id === selected || target === selected);
      if (active) { linked.add(id); linked.add(target); }
      const markup = `<path class="map-edge${active ? " active" : ""}" d="${d}" marker-end="url(#${active ? "arrow-active" : "arrow"})"></path>` +
        (active ? `<text class="map-edge-label" x="${(x1 + x2) / 2}" y="${(y1 + y2) / 2 - 6}" text-anchor="middle">${esc(direction)}</text>` : "");
      (active ? activeEdges : edges).push(markup);
    }
  }
  const startId = state.document.story.start_location;
  const nodes = ids.map(id => {
    const location = locations()[id], point = positions.get(id);
    const classes = ["map-node", id === selected ? "selected" : "", linked.has(id) && id !== selected ? "linked" : "", selected && id !== selected && !linked.has(id) ? "dim" : "", id === startId ? "start" : ""].filter(Boolean).join(" ");
    const label = location.name || id;
    return `<g class="${classes}" data-location="${esc(id)}" role="button" tabindex="0" aria-label="${esc(label)}" transform="translate(${point.x},${point.y})"><rect width="${nodeW}" height="${nodeH}"></rect><text x="14" y="24">${esc(label.length > 24 ? label.slice(0, 23) + "…" : label)}</text><text x="14" y="43" class="map-label">${esc(id.length > 28 ? id.slice(0, 27) + "…" : id)}${id === startId ? " · start" : ""}</text></g>`;
  }).join("");
  svg.innerHTML = `<defs><marker id="arrow" markerWidth="8" markerHeight="8" refX="7" refY="4" orient="auto"><path d="M0,0 L8,4 L0,8 z" fill="#4d5f56"></path></marker><marker id="arrow-active" markerWidth="8" markerHeight="8" refX="7" refY="4" orient="auto"><path d="M0,0 L8,4 L0,8 z" fill="#c6dfaa"></path></marker></defs>${edges.join("")}${activeEdges.join("")}${nodes}`;
  svg.querySelectorAll("[data-location]").forEach(node => {
    node.addEventListener("click", () => selectLocation(node.dataset.location));
    node.addEventListener("keydown", event => {
      if (event.key === "Enter" || event.key === " ") {
        event.preventDefault();
        selectLocation(node.dataset.location);
      }
    });
  });
}

function renderAgeAssessments() {
  const assessments = state.document.manifest.age_assessments || [];
  const used = new Set(assessments.map(assessment => assessment.system));
  const records = assessments.map((assessment, index) => {
    const system = state.ratingSystems.find(item => item.id === assessment.system);
    const systemOptions = state.ratingSystems
      .filter(item => item.id === assessment.system || !used.has(item.id))
      .map(item => `<option value="${esc(item.id)}" ${item.id === assessment.system ? "selected" : ""}>${esc(item.label)}</option>`).join("");
    const levelOptions = (system?.levels || []).map(level =>
      `<option value="${esc(level.value)}" ${level.value === assessment.level ? "selected" : ""}>${esc(level.label)}</option>`
    ).join("");
    const levelControl = system?.id === "custom"
      ? `<input type="number" min="0" max="120" step="1" value="${esc(assessment.level)}" data-assessment-level="${index}">`
      : `<select data-assessment-level="${index}">${levelOptions}</select>`;
    return `<div class="record"><div class="record-heading"><strong>Author assessment ${index + 1}</strong><button type="button" class="remove-button" data-remove-assessment="${index}">Remove</button></div>
      <div class="field-grid">
        <div class="field"><label>Reference system<select data-assessment-system="${index}">${systemOptions}</select></label></div>
        <div class="field"><label>Age or category${levelControl}</label></div>
      </div></div>`;
  }).join("");
  return `<section class="section"><div class="section-heading"><h3>Age assessments</h3><button type="button" id="addAssessment" ${used.size >= state.ratingSystems.length ? "disabled" : ""}>Add assessment</button></div>
    <p class="muted">Unrated stories and unassessed systems must be treated as mature. These are your own assessments, not official ratings; by choosing them you take responsibility for their accuracy. They do not verify age or control AI-generated content.</p>
    ${records || "<p>Unrated - treat as mature.</p>"}</section>`;
}

function addAgeAssessment() {
  const assessments = state.document.manifest.age_assessments ??= [];
  const system = state.ratingSystems.find(item => !assessments.some(assessment => assessment.system === item.id));
  if (!system?.levels?.length) {
    setMessage("No further age reference systems are available.", true);
    return;
  }
  assessments.push({ system: system.id, level: system.default_level || system.levels.at(-1).value });
  state.dirty = true;
  renderEditor();
  scheduleValidation();
}

function updateAgeAssessment(index, field, value) {
  const assessments = state.document.manifest.age_assessments;
  const assessment = assessments?.[index];
  if (!assessment) {
    setMessage("Could not update the age assessment.", true);
    return;
  }
  if (field === "system") {
    const system = state.ratingSystems.find(item => item.id === value);
    if (!system?.levels?.length || assessments.some((item, i) => i !== index && item.system === value)) {
      setMessage("Choose an available age reference system.", true);
      renderEditor();
      return;
    }
    assessment.system = value;
    assessment.level = system.default_level || system.levels.at(-1).value;
    state.dirty = true;
    renderEditor();
  } else {
    const system = state.ratingSystems.find(item => item.id === assessment.system);
    if (!system?.levels.some(level => level.value === value)) {
      setMessage("Choose a valid age assessment.", true);
      renderEditor();
      return;
    }
    assessment.level = value;
    state.dirty = true;
  }
  scheduleValidation();
}

function removeAgeAssessment(index) {
  state.document.manifest.age_assessments.splice(index, 1);
  state.dirty = true;
  renderEditor();
  scheduleValidation();
}

function renderEditor() {
  if (!state.document) return;
  normalizeDocument(state.document);
  const story = state.document.story;
  const manifest = state.document.manifest;
  byId("welcome").hidden = true;
  byId("editor").hidden = false;
  byId("saveStory").disabled = false;
  byId("exportStory").disabled = false;
  byId("installStory").disabled = false;
  byId("previewStory").disabled = false;
  byId("playtestStory").disabled = false;
  const ids = Object.keys(locations()).sort();
  if (!ids.includes(state.selectedLocation)) state.selectedLocation = ids[0] || "";
  renderMap();
  const location = locations()[state.selectedLocation];
  const sceneForm = location
    ? `<section class="section"><div class="section-heading"><h3>Scene: ${esc(location.name || state.selectedLocation)}</h3><div class="panel-actions">${state.document.story.start_location === state.selectedLocation ? `<span class="scene-start">Start scene</span>` : `<button type="button" id="makeStart">Make start</button>`}<button type="button" class="remove-button" id="removeScene">Remove scene</button></div></div>
       <div class="field-grid">
         <div class="field"><label>Scene ID<input id="sceneIdInput" type="text" value="${esc(state.selectedLocation)}"></label></div>
         ${renderField(text("", "Scene name"), location.name, ["story", "locations", state.selectedLocation, "name"])}
         ${renderField(text("", "Description", true, true), location.description, ["story", "locations", state.selectedLocation, "description"], true)}
         ${renderField(text("", "Event ID"), location.event_id, ["story", "locations", state.selectedLocation, "event_id"])}
       </div>
       ${renderField(locationSchema.fields[3], location.exits, ["story", "locations", state.selectedLocation, "exits"], true)}
       ${locationSchema.fields.slice(4).map(field => renderField(field, location[field.key ?? toSnake(field.label)], ["story", "locations", state.selectedLocation, field.key ?? toSnake(field.label)], true)).join("")}
       <button id="addAsset" type="button">Add image asset</button><p class="muted">${(state.document.assets || []).length} package asset(s)</p>
       </section>`
    : `<p class="muted">Add a scene to begin building your story.</p>`;
  const metadataFields = metadataSchema.fields.map(field => {
    const key = toSnake(field.label);
    let value = manifest[key];
    if (key === "story_version") value = story.version;
    return renderField({ ...field, key }, value, ["manifest", key], field.wide);
  }).join("");
  const storyFields = storySchema.fields
    .filter(field => field.label !== "Locations")
    .map(field => renderField({ ...field, key: field.key ?? toSnake(field.label) }, story[field.key ?? toSnake(field.label)], ["story", field.key ?? toSnake(field.label)], true))
    .join("");
  const storyView = state.view === "story";
  byId("detailsHeading").textContent = storyView ? "Story settings" : "Scene details";
  byId("storySettings").setAttribute("aria-pressed", String(storyView));
  storyEditor.innerHTML = storyView ? `
    <div class="section"><h3>Package details</h3><div class="field-grid">${metadataFields}
      <div class="field wide"><label>Story ID<input type="text" value="${esc(story.id)}" disabled></label></div></div></div>
    ${renderAgeAssessments()}
    <section class="section"><div class="section-heading"><h3>Story-wide details</h3></div><div class="field-grid">${storyFields}</div></section>
    <section class="section"><div class="section-heading"><h3>Package images</h3><button type="button" id="manageAssets">Add image</button></div>
      ${(state.document.assets || []).map((asset, index) => `<div class="scene-row"><span>${esc(asset.path)} (${esc(asset.mediaType)})</span><button type="button" class="remove-button" data-remove-asset="${index}">Remove</button></div>`).join("")}
    </section>` : sceneForm;
  storyEditor.querySelectorAll("[data-path]:not([data-map-key])").forEach(control => {
    control.addEventListener("input", updateField);
    control.addEventListener("change", updateField);
  });
  storyEditor.querySelectorAll("[data-action]").forEach(button => button.addEventListener("click", handleCollectionAction));
  storyEditor.querySelectorAll("[data-map-key]").forEach(input => input.addEventListener("change", renameMapKey));
  storyEditor.querySelector("#makeStart")?.addEventListener("click", () => {
    state.document.story.start_location = state.selectedLocation;
    state.dirty = true;
    renderEditor();
    scheduleValidation();
  });
  storyEditor.querySelector("#removeScene")?.addEventListener("click", removeSelectedScene);
  storyEditor.querySelector("#sceneIdInput")?.addEventListener("change", event => renameScene(event.currentTarget.value));
  storyEditor.querySelector("#addAsset")?.addEventListener("click", () => byId("assetPicker").click());
  storyEditor.querySelector("#manageAssets")?.addEventListener("click", () => byId("assetPicker").click());
  storyEditor.querySelectorAll("[data-remove-asset]").forEach(button => button.addEventListener("click", () => removeAsset(Number(button.dataset.removeAsset))));
  storyEditor.querySelector("#addAssessment")?.addEventListener("click", addAgeAssessment);
  storyEditor.querySelectorAll("[data-remove-assessment]").forEach(button => button.addEventListener("click", () => removeAgeAssessment(Number(button.dataset.removeAssessment))));
  storyEditor.querySelectorAll("[data-assessment-system]").forEach(input => input.addEventListener("change", () => updateAgeAssessment(Number(input.dataset.assessmentSystem), "system", input.value)));
  storyEditor.querySelectorAll("[data-assessment-level]").forEach(input => input.addEventListener("change", () => updateAgeAssessment(Number(input.dataset.assessmentLevel), "level", input.value)));
}

function toSnake(value) {
  return value
    .replace(/([a-z0-9])([A-Z])/g, "$1_$2")
    .replace(/([A-Z])([A-Z][a-z])/g, "$1_$2")
    .replace(/[^A-Za-z0-9]+/g, "_")
    .replace(/^_+|_+$/g, "")
    .toLowerCase();
}

function selectLocation(id) {
  state.selectedLocation = id; state.view = "scene";
  renderMap();
  renderEditor();
}

function updateField(event) {
  const input = event.currentTarget;
  const path = JSON.parse(input.dataset.path);
  const schema = path[0] === "manifest" && path[1] === "story_version" ? "storyVersion" : null;
  let value = input.type === "checkbox" ? input.checked : input.type === "number" ? Number(input.value) : input.value;
  setAt(state.document, path, value);
  state.dirty = true;
  if (schema === "storyVersion") state.document.story.version = value;
  if (path[0] === "manifest" && path[1] === "title") state.document.story.title = value;
  if (path[0] === "story" && path[1] === "title") state.document.manifest.title = value;
  scheduleValidation();
  if (path.includes("exits") || (path[1] === "locations" && path.at(-1) === "name")) renderMap();
}

function handleCollectionAction(event) {
  const button = event.currentTarget;
  const path = JSON.parse(button.dataset.path);
  const collection = getAt(state.document, path);
  switch (button.dataset.action) {
    case "array-add":
      if (!Array.isArray(getAt(state.document, path))) setAt(state.document, path, []);
      {
        const schema = findSchema(path);
        getAt(state.document, path).push(defaultFor(schema?.type === "array" ? schema.item : schema));
        if (path[0] === "story" && path[1] === "locations" && path[3] === "puzzles" && path.length === 4) {
          state.document.manifest.story_format_version = "1.2.0";
        }
      }
      break;
    case "array-remove":
      collection.splice(Number(button.dataset.index), 1);
      break;
    case "map-add": {
      const map = getAt(state.document, path) || {};
      if (getAt(state.document, path) == null) setAt(state.document, path, map);
      let key = "new_item", suffix = 2;
      while (Object.hasOwn(map, key)) key = `new_item_${suffix++}`;
      const schema = findSchema(path);
      map[key] = schema?.type === "map" ? defaultFor(schema.value) : {};
      break;
    }
    case "map-remove":
      delete collection[button.dataset.key];
      break;
    case "optional-add":
      setAt(state.document, path, defaultFor(findSchema(path).schema));
      break;
    case "optional-remove":
      setAt(state.document, path, null);
      break;
  }
  state.dirty = true;
  renderEditor();
  scheduleValidation();
}

function findSchema(path) {
  if (path[0] === "story" && path[1] === "locations") {
    if (path.length === 2) return { type: "map", value: locationSchema };
    if (path.length === 3) return locationSchema;
    const field = path[3];
    const schema = locationSchema.fields.find(candidate => (candidate.key ?? toSnake(candidate.label)) === field);
    if (!schema) return null;
    if (path.length === 4) return schema;
    let current = schema;
    for (let i = 4; i < path.length; i++) {
      if (current.type === "optional") current = current.schema;
      if (current.type === "array") current = current.item;
      else if (current.type === "map") current = current.value;
      else if (current.type === "object") current = current.fields.find(f => (f.key ?? toSnake(f.label)) === path[i]);
      if (!current) return null;
    }
    return current;
  }
  let current = path[0] === "story" ? storySchema : metadataSchema;
  for (const part of path.slice(1)) {
    if (current.type === "optional") current = current.schema;
    if (current.type === "object") current = current.fields.find(field => (field.key ?? toSnake(field.label)) === part);
    else if (current.type === "array") current = current.item;
    else if (current.type === "map") current = current.value;
    if (!current) return null;
  }
  return current;
}

function renameMapKey(event) {
  const input = event.currentTarget, parentPath = JSON.parse(input.dataset.path);
  const oldKey = input.dataset.mapKey, newKey = input.value.trim(), map = getAt(state.document, parentPath);
  if (!newKey || newKey === oldKey || Object.hasOwn(map, newKey)) {
    input.value = oldKey;
    return;
  }
  const next = Object.fromEntries(Object.entries(map).map(([key, value]) => [key === oldKey ? newKey : key, value]));
  setAt(state.document, parentPath, next);
  if (parentPath[0] === "story" && parentPath[1] === "locations" && parentPath[3] === "exits") {
    const locationID = parentPath[2];
    const requirements = locations()[locationID].exit_requirements;
    if (requirements && Object.hasOwn(requirements, oldKey)) {
      requirements[newKey] = requirements[oldKey];
      delete requirements[oldKey];
    }
    for (const location of Object.values(locations())) {
      for (const puzzle of location.puzzles || []) {
        if (puzzle.close_exit?.location === locationID && puzzle.close_exit.direction === oldKey) puzzle.close_exit.direction = newKey;
      }
    }
  }
  state.dirty = true;
  renderEditor();
  scheduleValidation();
}

function sceneIDFromName(value) {
  const base = value.toLowerCase().trim().replace(/[^a-z0-9]+/g, "_").replace(/^_+|_+$/g, "") || "scene";
  let id = base, n = 2;
  while (Object.hasOwn(locations(), id)) id = `${base}_${n++}`;
  return id;
}

function addScene() {
  const id = sceneIDFromName(`scene_${Object.keys(locations()).length + 1}`);
  locations()[id] = { id, name: "New Scene", description: "", exits: {} };
  const previous = locations()[state.selectedLocation];
  if (previous) {
    const direction = ["north", "east", "south", "west"].find(value => !Object.hasOwn(previous.exits || {}, value));
    if (direction) {
      previous.exits ??= {};
      previous.exits[direction] = id;
    }
  }
  if (!state.document.story.start_location) state.document.story.start_location = id;
  state.dirty = true;
  state.selectedLocation = id; state.view = "scene";
  renderEditor();
  scheduleValidation();
}

function renameScene(newID) {
  const oldID = state.selectedLocation;
  newID = newID.trim().toLowerCase().replace(/[^a-z0-9_-]+/g, "_");
  if (!newID || newID === oldID || Object.hasOwn(locations(), newID)) {
    const input = byId("sceneIdInput");
    if (input) input.value = oldID;
    return;
  }
  const oldLocation = locations()[oldID];
  delete locations()[oldID];
  oldLocation.id = newID;
  locations()[newID] = oldLocation;
  if (state.document.story.start_location === oldID) state.document.story.start_location = newID;
  for (const location of Object.values(locations())) {
    for (const [direction, target] of Object.entries(location.exits || {})) if (target === oldID) location.exits[direction] = newID;
    for (const puzzle of location.puzzles || []) {
      if (puzzle.close_exit?.location === oldID) puzzle.close_exit.location = newID;
    }
  }
  state.selectedLocation = newID; state.view = "scene";
  state.dirty = true;
  renderEditor();
  scheduleValidation();
}

function removeSelectedScene() {
  const id = state.selectedLocation;
  if (!id || Object.keys(locations()).length < 2) {
    setMessage("A story must have at least one scene.", true);
    return;
  }
  delete locations()[id];
  for (const location of Object.values(locations())) {
    for (const [direction, target] of Object.entries(location.exits || {})) {
      if (target === id) {
        delete location.exits[direction];
        if (location.exit_requirements) delete location.exit_requirements[direction];
      }
    }
  }
  if (state.document.story.start_location === id) state.document.story.start_location = Object.keys(locations()).sort()[0];
  state.selectedLocation = state.document.story.start_location; state.view = "scene";
  state.dirty = true;
  renderEditor();
  scheduleValidation();
}

function removeAsset(index) {
  state.document.assets.splice(index, 1);
  state.dirty = true;
  renderEditor();
  scheduleValidation();
}

async function addAssets(files) {
  for (const file of files) {
    if (!["image/png", "image/jpeg"].includes(file.type)) {
      setMessage(`${file.name}: only PNG and JPEG images are supported.`, true);
      continue;
    }
    const encoded = await new Promise((resolve, reject) => {
      const reader = new FileReader();
      reader.onload = () => resolve(String(reader.result).split(",")[1]);
      reader.onerror = () => reject(new Error(`Could not read ${file.name}.`));
      reader.readAsDataURL(file);
    });
    const safeName = file.name.replace(/[\\/]/g, "_");
    const path = `assets/${safeName}`;
    if (state.document.assets.some(asset => asset.path === path)) {
      setMessage(`${safeName} is already in this package.`, true);
      continue;
    }
    state.document.assets.push({ path, mediaType: file.type, data: encoded });
    state.dirty = true;
  }
  renderEditor();
  scheduleValidation();
}

async function validate() {
  if (!state.document) return;
  const generation = ++state.validationGeneration;
  try {
    const result = await backend().ValidateStory(state.document);
    if (generation !== state.validationGeneration) return;
    const panel = byId("validation");
    const badge = byId("validationBadge");
    const hasClosure = Object.values(state.document.story.locations).some(location => (location.puzzles || []).some(puzzle => puzzle.close_exit));
    const warning = hasClosure ? "<p>Warning: a puzzle can permanently close a path and may make the story unwinnable. Playtest the affected routes; this warning cannot detect every lockout.</p>" : "";
    if (result.issues?.length) {
      badge.textContent = `${result.issues.length} issue(s)`;
      badge.className = "validation-badge invalid";
      panel.hidden = false;
      panel.innerHTML = `<strong>Fix these before exporting or installing:</strong><ul>${result.issues.map(issue => `<li><code>${esc(issue.path)}</code> — ${esc(issue.message)} ${issue.suggested_fix ? `<span class="muted">${esc(issue.suggested_fix)}</span>` : ""}</li>`).join("")}</ul>${warning}`;
    } else {
      badge.textContent = "Story is valid";
      badge.className = "validation-badge valid";
      panel.hidden = !warning;
      panel.innerHTML = warning;
    }
  } catch (error) {
    if (generation !== state.validationGeneration) return;
    byId("validationBadge").textContent = "Validation failed";
    byId("validationBadge").className = "validation-badge invalid";
    setMessage(error.message || "Could not validate this story.", true);
  }
}

function scheduleValidation() {
  clearTimeout(state.validationTimer);
  state.validationGeneration++;
  byId("validationBadge").textContent = "Checking…";
  byId("validationBadge").className = "validation-badge";
  state.validationTimer = setTimeout(validate, 350);
}

function startTemplates(templates) {
  byId("templateCards").innerHTML = templates.map(template => `<button class="template-card" type="button" data-template="${esc(template.id)}"><strong>${esc(template.name)}</strong><span>${esc(template.description)}</span></button>`).join("");
  byId("templateCards").querySelectorAll("[data-template]").forEach(button => button.addEventListener("click", () => createStory(button.dataset.template)));
}

async function createStory(template) {
  try {
    state.document = normalizeDocument(await backend().NewStory(template));
    state.dirty = false;
    state.selectedLocation = state.document.story.start_location; state.view = "scene";
    setMessage("New story ready. It has not been added to the game.");
    renderEditor();
    await validate();
  } catch (error) {
    setMessage(error.message || "Could not create the story.", true);
  }
}

async function openStory() {
  if (state.dirty && !window.confirm("Discard your unsaved changes before opening another story?")) return;
  try {
    const doc = await backend().OpenStory();
    if (!doc?.manifest?.story_id) return;
    state.document = normalizeDocument(doc);
    state.dirty = false;
    state.selectedLocation = state.document.story.start_location; state.view = "scene";
    setMessage("Story opened.");
    renderEditor();
    await validate();
  } catch (error) {
    setMessage(error.message || "Could not open the story.", true);
  }
}

async function refreshContinueButton() {
  const button = byId("continueLast");
  const name = await backend().LastStoryName().catch(() => "");
  button.hidden = !name;
  button.textContent = name ? `Continue where you left off: ${name}` : "";
}

async function continueLastStory() {
  if (state.dirty && !window.confirm("Discard your unsaved changes before continuing the last story?")) return;
  try {
    const doc = await backend().ContinueLastStory();
    if (!doc?.manifest?.story_id) return;
    state.document = normalizeDocument(doc);
    state.dirty = false;
    state.selectedLocation = state.document.story.start_location; state.view = "scene";
    setMessage("Story opened.");
    renderEditor();
    await validate();
  } catch (error) {
    setMessage(error.message || "Could not open the last story.", true);
    refreshContinueButton();
  }
}

async function saveStory() {
  try {
    normalizeDocument(state.document);
    const savedDocument = JSON.stringify(state.document);
    const summary = await backend().SaveStory(state.document);
    if (!summary?.story_id) return;
    if (JSON.stringify(state.document) === savedDocument) state.dirty = false;
    setMessage(`Saved ${summary.title}.`);
    await validate();
  } catch (error) {
    setMessage(error.message || "Could not save the story.", true);
  }
}

async function exportStory() {
  try {
    normalizeDocument(state.document);
    const summary = await backend().ExportStory(state.document);
    if (summary?.story_id) {
      setMessage(`Exported ${summary.title}.`);
    }
  } catch (error) {
    setMessage(error.message || "Could not export the story.", true);
  }
}

async function installStory() {
  try {
    normalizeDocument(state.document);
    const list = await backend().GetInstalledStories();
    const exists = list.stories?.some(story => story.story_id === state.document.story.id && story.story_version === state.document.story.version);
    const replace = exists && window.confirm("This story version is already in the game. Replace it?");
    if (exists && !replace) return;
    const result = await backend().InstallStory(state.document, replace);
    setMessage(`Added ${result.title} to the game.`);
  } catch (error) {
    setMessage(error.message || "Could not add the story to the game.", true);
  }
}

async function playtestStory() {
  try {
    normalizeDocument(state.document);
    const launched = await backend().PlaytestStory(state.document);
    if (launched) setMessage("Playtest launched. The game will use a temporary session.");
  } catch (error) {
    setMessage(error.message || "Could not start the playtest.", true);
  }
}

function previewScene() {
  const location = locations()[state.selectedLocation];
  if (!location) {
    setMessage("Select a scene to preview.", true);
    return;
  }
  const entities = (location.entities || []).filter(entity => entity.visible);
  const exits = Object.entries(location.exits || {});
  byId("scenePreviewContent").innerHTML = `
    <h3>${esc(location.name || state.selectedLocation)}</h3>
    <p>${esc(location.description || "No description yet.")}</p>
    <h3>Visible characters and objects</h3>
    ${entities.length ? `<ul>${entities.map(entity => `<li><strong>${esc(entity.name)}</strong>: ${esc(entity.description)}</li>`).join("")}</ul>` : "<p>None.</p>"}
    <h3>Exits</h3>
    ${exits.length ? `<ul>${exits.map(([direction, target]) => `<li>${esc(direction)} → ${esc(locations()[target]?.name || target)}${location.exit_requirements?.[direction]?.length ? " (conditions apply)" : ""}</li>`).join("")}</ul>` : "<p>None.</p>"}`;
  byId("scenePreview").showModal();
}

async function openAuthoringGuide() {
  try {
    byId("authoringGuideText").textContent = await backend().GetAuthoringGuide();
    byId("authoringGuide").showModal();
  } catch (error) {
    setMessage(error.message || "Could not load the AI authoring guide.", true);
  }
}

async function openReadme() {
  try {
    byId("readmeText").textContent = await backend().GetReadme();
    byId("readme").showModal();
  } catch (error) {
    setMessage(error.message || "Could not load the readme.", true);
  }
}

async function copyAuthoringGuide() {
  try {
    await backend().CopyAuthoringGuide();
    setMessage("AI authoring guide copied. Paste it into your preferred AI tool to create a story-authoring agent.");
  } catch (error) {
    setMessage(error.message || "Could not copy the AI authoring guide.", true);
  }
}

async function init() {
  if (!backend()) {
    setMessage("The authoring app did not connect to its desktop service.", true);
    return;
  }
  try {
    state.ratingSystems = await backend().GetAgeRatingSystems();
    startTemplates(await backend().GetTemplates());
    byId("libraryPath").textContent = `Game story library: ${await backend().GetContentRoot()}`;
  } catch (error) {
    setMessage(error.message || "Could not load story templates.", true);
  }
  byId("newStory").addEventListener("click", () => {
    if (state.dirty && !window.confirm("Discard your unsaved changes and start another story?")) return;
    state.document = null;
    state.dirty = false;
    clearTimeout(state.validationTimer);
    state.validationGeneration++;
    byId("editor").hidden = true;
    byId("welcome").hidden = false;
    for (const id of ["saveStory", "exportStory", "installStory", "previewStory", "playtestStory"]) byId(id).disabled = true;
    byId("validation").hidden = true;
    refreshContinueButton();
  });
  byId("continueLast").addEventListener("click", continueLastStory);
  refreshContinueButton();
  byId("welcomeOpen").addEventListener("click", openStory);
  byId("openStory").addEventListener("click", openStory);
  byId("saveStory").addEventListener("click", saveStory);
  byId("exportStory").addEventListener("click", exportStory);
  byId("installStory").addEventListener("click", installStory);
  byId("previewStory").addEventListener("click", previewScene);
  byId("playtestStory").addEventListener("click", playtestStory);
  byId("openAuthoringGuide").addEventListener("click", openAuthoringGuide);
  byId("openReadme").addEventListener("click", openReadme);
  byId("closeReadme").addEventListener("click", () => byId("readme").close());
  byId("copyAuthoringGuide").addEventListener("click", copyAuthoringGuide);
  byId("closeAuthoringGuide").addEventListener("click", () => byId("authoringGuide").close());
  byId("closeScenePreview").addEventListener("click", () => byId("scenePreview").close());
  byId("addScene").addEventListener("click", addScene);
  byId("wideMap").addEventListener("click", event => {
    const wide = byId("editor").classList.toggle("map-wide");
    event.currentTarget.setAttribute("aria-pressed", String(wide));
    event.currentTarget.textContent = wide ? "Normal map" : "Wide map";
  });
  byId("storySettings").addEventListener("click", () => { state.view = "story"; renderEditor(); });
  byId("assetPicker").addEventListener("change", event => addAssets([...event.target.files]).catch(error => setMessage(error.message, true)));
}

document.addEventListener("DOMContentLoaded", init);
