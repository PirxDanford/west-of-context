const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

function harness(overrides = {}) {
  const elements = new Map();
  function element(id) {
    if (!elements.has(id)) elements.set(id, {
      textContent: "", innerHTML: "", hidden: false, disabled: false,
      className: "", classList: { toggle() {} },
      showModal() { this.open = true; }, close() { this.open = false; }
    });
    return elements.get(id);
  }
  const service = {
    ValidateStory: async () => ({ issues: [] }),
    ...overrides
  };
  const context = vm.createContext({
    window: { go: { storyauthor: { Window: service } }, confirm: () => { throw new Error("unexpected confirmation"); } },
    document: { getElementById: element, addEventListener() {} },
    setTimeout, clearTimeout
  });
  vm.runInContext(fs.readFileSync(path.join(__dirname, "frontend", "app.js"), "utf8"), context);
  vm.runInContext(`
    state.document = {
      manifest: { story_id: "id", title: "Test", story_version: "1.0.0" },
      story: { id: "id", title: "Test", version: "1.0.0", start_location: "start",
        locations: { start: { name: "Start", description: "<script>", entities: [] } } }
    };
    state.selectedLocation = "start";
    state.dirty = true;
  `, context);
  return { context, element };
}

test("saving uses the returned story ID and clears dirty state", async () => {
  const h = harness({ SaveStory: async () => ({ story_id: "id", title: "Test" }) });
  await vm.runInContext("saveStory()", h.context);
  assert.equal(vm.runInContext("state.dirty", h.context), false);
  assert.equal(h.element("message").textContent, "Saved Test.");
});

test("edits made while saving remain dirty", async () => {
  let finish;
  const h = harness({ SaveStory: () => new Promise(resolve => { finish = resolve; }) });
  const saving = vm.runInContext("saveStory()", h.context);
  vm.runInContext('state.document.story.locations.start.name = "Changed"', h.context);
  finish({ story_id: "id", title: "Test" });
  await saving;
  assert.equal(vm.runInContext("state.dirty", h.context), true);
});

test("export does not mark the draft as saved", async () => {
  const h = harness({ ExportStory: async () => ({ story_id: "id", title: "Test" }) });
  await vm.runInContext("exportStory()", h.context);
  assert.equal(vm.runInContext("state.dirty", h.context), true);
  assert.equal(h.element("message").textContent, "Exported Test.");
});

test("installing another version does not ask to replace the existing one", async () => {
  let replace;
  const h = harness({
    GetInstalledStories: async () => ({ stories: [{ story_id: "id", story_version: "1.0.0" }] }),
    InstallStory: async (_, value) => { replace = value; return { title: "Test" }; }
  });
  vm.runInContext('state.document.story.version = "2.0.0"', h.context);
  await vm.runInContext("installStory()", h.context);
  assert.equal(replace, false);
  assert.equal(h.element("message").textContent, "Added Test to the game.");
});

test("scene preview escapes story text and opens the dialog", () => {
  const h = harness();
  vm.runInContext("previewScene()", h.context);
  assert.match(h.element("scenePreviewContent").innerHTML, /&lt;script&gt;/);
  assert.equal(h.element("scenePreview").open, true);
});

test("nested skill-check collections use the correct field schema", () => {
  const h = harness();
  const result = vm.runInContext(`findSchema([
    "story", "locations", "start", "entities", 0, "item_uses", 0, "check", "dice_sides"
  ])`, h.context);
  assert.equal(result.type, "array");
  assert.equal(result.item.type, "number");
});

test("AI help displays the bundled guide", async () => {
  const h = harness({ GetAuthoringGuide: async () => "Guide text" });
  await vm.runInContext("openAuthoringGuide()", h.context);
  assert.equal(h.element("authoringGuideText").textContent, "Guide text");
  assert.equal(h.element("authoringGuide").open, true);
});

test("readme displays the bundled document as text", async () => {
  const h = harness({ GetReadme: async () => "# Readme <script>" });
  await vm.runInContext("openReadme()", h.context);
  assert.equal(h.element("readmeText").textContent, "# Readme <script>");
  assert.equal(h.element("readme").open, true);
});

test("age assessments default to mature and remain independent by system", () => {
  const h = harness();
  vm.runInContext(`
    state.ratingSystems = [
      { id: "custom", label: "Custom", levels: [{ value: "0", label: "0+" }, { value: "18", label: "18+" }] },
      { id: "pegi", label: "PEGI reference", levels: [{ value: "3", label: "3+" }, { value: "18", label: "18+" }] }
    ];
    renderEditor = () => {};
    scheduleValidation = () => {};
    addAgeAssessment();
    addAgeAssessment();
    updateAgeAssessment(1, "level", "3");
  `, h.context);
  assert.equal(vm.runInContext("state.document.manifest.age_assessments[0].level", h.context), "18");
  assert.equal(vm.runInContext("state.document.manifest.age_assessments[1].level", h.context), "3");
  assert.match(vm.runInContext("renderAgeAssessments()", h.context), /not official ratings/);
  vm.runInContext("removeAgeAssessment(1); removeAgeAssessment(0);", h.context);
  assert.match(vm.runInContext("renderAgeAssessments()", h.context), /Unrated - treat as mature/);
});

test("puzzles upgrade the schema and warn about closing exits", async () => {
  const h = harness();
  vm.runInContext(`
    renderEditor = () => {};
    scheduleValidation = () => {};
    handleCollectionAction({currentTarget: {dataset: {
      action: "array-add", path: JSON.stringify(["story", "locations", "start", "puzzles"])
    }}});
    state.document.story.locations.start.puzzles[0].close_exit = { location: "start", direction: "east" };
  `, h.context);
  assert.equal(vm.runInContext("state.document.manifest.story_format_version", h.context), "1.2.0");
  await vm.runInContext("validate()", h.context);
  assert.match(h.element("validation").innerHTML, /may make the story unwinnable/);
  assert.equal(h.element("validation").hidden, false);
});

test("an older validation result cannot overwrite a newer one", async () => {
  const pending = [];
  const h = harness({ ValidateStory: () => new Promise(resolve => pending.push(resolve)) });
  const first = vm.runInContext("validate()", h.context);
  const second = vm.runInContext("validate()", h.context);
  pending[1]({ issues: [{ path: "story", message: "Invalid" }] });
  await second;
  pending[0]({ issues: [] });
  await first;
  assert.equal(h.element("validationBadge").textContent, "1 issue(s)");
});
