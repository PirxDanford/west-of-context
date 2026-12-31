const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

class Element {
  constructor(tag = 'div') {
    this.tag = tag;
    this.children = [];
    this.dataset = {};
    this.listeners = {};
    this.value = '';
  }
  append(...children) { this.children.push(...children); }
  replaceChildren(...children) { this.children = children; }
  setAttribute() {}
  addEventListener(name, callback) { this.listeners[name] = callback; }
  querySelectorAll(tag) {
    return this.children.flatMap(child => child instanceof Element
      ? [...(child.tag === tag ? [child] : []), ...child.querySelectorAll(tag)] : []);
  }
}

function harness() {
  const controls = new Element();
  const calls = [];
  const root = { querySelector: () => controls };
  const context = vm.createContext({
    document: { querySelector: () => root, createElement: tag => new Element(tag) },
    renderPlayContent() {},
    backend: () => ({ PlayAction: async (...args) => { calls.push(args); return { status: 'applied' }; } }),
    showMessage() {},
    refresh: async () => {}
  });
  const source = fs.readFileSync(path.join(__dirname, 'frontend', 'app.js'), 'utf8');
  const start = source.indexOf('function renderLive(data) {');
  const end = source.indexOf('async function renderReplayPlayView', start);
  assert.ok(start >= 0 && end > start);
  vm.runInContext(source.slice(start, end), context);
  return { context, controls, calls };
}

test('puzzle controls are limited to isolated playtests and submit player input', async () => {
  const h = harness();
  const data = {
    session: { gameId: 'game-1' },
    availableExits: [{ direction: 'east' }],
    puzzles: [{ id: 'riddle', prompt: 'Answer?', attempts: 0 }],
    playtest: false
  };
  h.context.data = data;
  vm.runInContext('renderLive(data)', h.context);
  assert.equal(h.controls.children.length, 0);
  data.playtest = true;
  vm.runInContext('renderLive(data)', h.context);
  const section = h.controls.children[1];
  const form = section.children.find(child => child.tag === 'form');
  form.children[0].value = 'sun';
  form.listeners.submit({ preventDefault() {} });
  await new Promise(resolve => setImmediate(resolve));
  assert.deepEqual(h.calls[0], ['game-1', 'answer', 'riddle', 'sun']);
});
