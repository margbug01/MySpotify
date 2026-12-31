const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const timers = new Map();
const instances = [];
const intervals = new Map();
const events = [];
const elements = [];
let rejectEnd = false;
let timerID = 0;
let now = 0;
class Hls {
  static Events = { ERROR: 'error' };
  static ErrorTypes = {};
  constructor(config) { this.config = config; this.starts = []; instances.push(this); }
  on() {}
  loadSource() {}
  attachMedia(audio) { this.audio = audio; }
  stopLoad() { this.stopped = true; }
  startLoad(position) { this.starts.push(position); this.stopped = false; }
  destroy() { this.destroyed = true; }
}
// A key session whose closed never settles of itself, as Android's WebView
// leaves it.
class MediaKeySession {
  close() { return Promise.resolve(); }
  get closed() { return new Promise(() => {}); }
}
// made is how many elements there were when the page last took an action.
const session = { handlers: {}, setActionHandler(action, fn) { this.handlers[action] = fn; this.made = elements.length; } };
const context = vm.createContext({
  Hls, MediaKeySession, window: {}, navigator: { mediaSession: session },
  MediaMetadata: class { constructor(info) { Object.assign(this, info); } },
  AbortController, AbortSignal, performance: { now: () => now },
  fetch: (url, options) => {
    const event = JSON.parse(options.body);
    events.push(event);
    return Promise.resolve({ ok: !(rejectEnd && event.type === 'ended'), status: 503 });
  },
  setInterval: (fn) => { intervals.set(++timerID, fn); return timerID; },
  clearInterval: (id) => intervals.delete(id),
  setTimeout: (fn) => { timers.set(++timerID, fn); return timerID; },
  clearTimeout: (id) => timers.delete(id),
  document: { body: { append() {} }, createElement: () => {
    const element = {
      currentTime: 0, duration: 250, readyState: 1, paused: false, seeking: false,
      buffered: { length: 1, start: () => 220, end: () => 250 },
      handlers: {},
      addEventListener(name, fn) { this.handlers[name] = fn; },
      play() { this.paused = false; return Promise.resolve(); },
      pause() { this.paused = true; }, remove() { this.removed = true; },
      removeAttribute(name) { delete this[name]; }, load() { this.loads = (this.loads || 0) + 1; },
    };
    elements.push(element);
    return element;
  } },
});
const source = fs.readFileSync(__dirname + '/player.html', 'utf8').match(/<script>([\s\S]*?)<\/script>/)[1];
vm.runInContext(source, context);
context.vinyl = context.window.vinyl;
const player = context.vinyl;
// The system receives the track and its cover as metadata; replacing it
// keeps next/previous/seek actions available on the current page.
player.meta({ title: 'Song', artist: 'Singer', album: 'Album', artwork: 'data:image/png;base64,aA==' });
assert.equal(session.metadata.title, 'Song');
assert.equal(session.metadata.artist, 'Singer');
assert.equal(session.metadata.artwork[0].src, 'data:image/png;base64,aA==');
assert.equal(typeof session.handlers.nexttrack, 'function');
assert.equal(typeof session.handlers.seekto, 'function');
// A short pause reuses the pipeline; a longer one stops loading and resumes at its position.
player.load(1);
const first = instances[0];
player.play(1);
player.pause(1);
player.play(1);
assert.equal(timers.size, 0);
assert.equal(first.starts.length, 0);
player.pause(1);
const expired = [...timers.values()][0];
timers.clear();
expired();
assert.equal(first.stopped, true);
first.audio.currentTime = 23;
player.play(1);
assert.deepEqual(first.starts, [23]);
assert.equal(first.config.backBufferLength, 30);
// Switching tracks cancels old pause callbacks and never stops the new track.
player.pause(1);
const stale = [...timers.values()][0];
player.load(2);
stale();
assert.equal(timers.size, 0);
assert.equal(first.destroyed, true);
assert.equal(first.audio.removed, true);
assert.equal(instances[1].stopped, undefined);
player.pause(2);
player.unload(2);
assert.equal(timers.size, 0);
// WebKit pauses and plays the element itself for the system (the media
// keys, Control Center, apps such as Mami): the page tells Vinyl, with how
// many times Vinyl had asked, and loads again what a long pause stopped.
// Vinyl's own pause, and the one at the end, are Vinyl's.
player.load(7);
const sys = elements.at(-1);
const sysHls = instances.at(-1);
// WebKit forgot the actions the page took while no element played, and
// offered the system 15-second skips instead of the next track (#30): each
// element takes them as it plays.
session.made = 0;
sys.handlers.playing();
assert.equal(session.made, elements.length);
const reported = () => events.filter(event => event.gen === 7 && event.type.startsWith('system-')).map(event => event.type + '@' + event.seq);
player.play(7, 1);
sys.paused = true;
sys.handlers.pause();
assert.deepEqual(reported(), ['system-pause@1']);
assert.equal(timers.size, 1);
const resting = [...timers.values()][0];
timers.clear();
resting();
assert.equal(sysHls.stopped, true);
sys.currentTime = 40;
sys.paused = false;
sys.handlers.play();
assert.deepEqual(reported(), ['system-pause@1', 'system-play@1']);
assert.deepEqual(sysHls.starts, [40]);
player.pause(7, 2);
sys.handlers.pause();
player.play(7, 3);
sys.handlers.play();
sys.ended = true;
sys.paused = true;
sys.handlers.pause();
assert.deepEqual(reported(), ['system-pause@1', 'system-play@1']);
// The skips it passes the page skip.
session.handlers.nexttrack();
session.handlers.previoustrack();
assert.deepEqual(reported(), ['system-pause@1', 'system-play@1', 'system-next@0', 'system-previous@0']);
// The system's progress bar seeks where it asks.
session.handlers.seekto({ action: 'seekto', seekTime: 42.5 });
assert.deepEqual(events.at(-1), { gen: 7, type: 'system-seek', t: 42.5, msg: '', seq: 0 });
player.unload(7);
// WebKit pauses an element taken out of the page: that is not the system's.
sys.ended = false;
sys.handlers.pause();
assert.equal(reported().length, 5);
assert.equal(timers.size, 0);
session.handlers.nexttrack();
assert.equal(events.filter(event => event.type === 'system-next').length, 1);

async function checkEndings() {
  // A fully buffered tail that stops advancing used to wait forever for ended.
  player.load(3);
  player.play(3);
  const audio = instances.at(-1).audio;
  const tick = () => { for (const fn of intervals.values()) fn(); };
  const ended = () => events.filter(event => event.type === 'ended');
  audio.handlers.playing();
  audio.currentTime = 249.9;
  tick();
  for (let count = 0; count < 3; count++) tick();
  assert.equal(ended().length, 0);
  tick();
  assert.equal(ended().length, 1);
  assert.equal(ended()[0].msg, 'tail stalled');
  audio.handlers.ended();
  tick();
  assert.equal(ended().length, 1);
  await new Promise(setImmediate);

  // A repeat uses a new sequence; failed delivery retries the same sequence.
  player.seek(3, 0);
  rejectEnd = true;
  audio.handlers.ended();
  await new Promise(setImmediate);
  assert.equal(timers.size, 1);
  const retry = [...timers.values()][0];
  timers.clear();
  rejectEnd = false;
  await retry();
  assert.equal(ended().length, 3);
  assert.deepEqual(ended().map(event => event.seq), [1, 2, 2]);
  player.unload(3);
  assert.equal(intervals.size, 0);
  await retry();
  assert.equal(ended().length, 3);

  // Pauses, seeks, incomplete buffers and stalls away from the tail must not skip.
  for (const mode of ['pause', 'seek', 'buffer', 'middle', 'moving', 'unheard']) {
    player.load(4);
    player.play(4);
    const current = instances.at(-1).audio;
    current.currentTime = 249.9;
    if (mode !== 'unheard') current.handlers.playing();
    if (mode === 'pause') player.pause(4);
    if (mode === 'seek') current.seeking = true;
    if (mode === 'buffer') current.buffered.end = () => 249.5;
    if (mode === 'middle') current.currentTime = 100;
    if (mode === 'moving') current.currentTime = 249.76;
    for (let count = 0; count < 6; count++) {
      if (mode === 'moving') current.currentTime += 0.01;
      tick();
    }
    assert.equal(ended().length, 3, mode);
    player.unload(4);
  }
  assert.equal(timers.size, 0);
  assert.equal(intervals.size, 0);

  // A file, an episode's where its podcast keeps it, plays as it is: the
  // element loads it, no hls.js, and it says how long it is once loaded.
  const made = instances.length;
  player.load(5, 'file');
  const file = elements.at(-1);
  assert.equal(instances.length, made);
  assert.equal(file.src, '/m/5/0');
  file.duration = 754.5;
  file.handlers.loadedmetadata();
  assert.deepEqual(events.filter(event => event.gen === 5 && event.type === 'duration').map(event => event.t), [754.5]);
  player.play(5);
  assert.equal(file.paused, false);
  player.unload(5);
  assert.equal(file.removed, true);
  assert.equal(file.src, undefined);
  // A song's manifest said already.
  player.load(6);
  elements.at(-1).handlers.loadedmetadata();
  assert.equal(events.filter(event => event.gen === 6 && event.type === 'duration').length, 0);
  player.unload(6);
  assert.equal(intervals.size, 0);
  // The old song stays audible while the new one buffers. The overlap uses
  // only the time left once the new one plays; pausing ends it immediately.
  for (const mode of ['playing', 'ended', 'pause']) {
    player.load(8);
    const outgoing = elements.at(-1);
    player.play(8);
    outgoing.currentTime = 244;
    const before = events.length;
    player.leave(8);
    player.load(9, null, 6);
    const incoming = elements.at(-1);
    player.play(9);
    now += 4000;
    outgoing.currentTime = 248;
    tick();
    assert.equal(outgoing.volume, 1, 'the next song is still buffering');
    assert.equal(incoming.volume, 0);
    assert.ok(!events.slice(before).some(e => e.type === 'faded'));
    if (mode === 'ended') outgoing.handlers.ended();
    if (mode === 'pause') player.pause(9);
    incoming.handlers.playing();
    if (mode === 'playing') {
      now += 1000;
      tick();
      assert.ok(Math.abs(incoming.volume - Math.SQRT1_2) < 1e-9);
      assert.ok(Math.abs(outgoing.volume - Math.SQRT1_2) < 1e-9);
      now += 1000;
      tick();
    }
    assert.equal(incoming.volume, 1, mode);
    assert.equal(outgoing.removed, true, mode);
    assert.deepEqual(events.slice(before).filter(e => e.type === 'faded').map(e => e.gen), [8], mode);
    player.unload(9);
    assert.equal(intervals.size, 0);
  }
  // A session closed on Android's WebView kept closed pending, which hls.js
  // waits on before the next track's keys: every track after the first in a
  // page stayed at 0:00. Closed, it settles.
  const key = new context.MediaKeySession();
  const settled = (p) => Promise.race([p.then(() => true), new Promise(r => setImmediate(() => r(false)))]);
  assert.equal(await settled(key.closed), false, 'open, a session is not closed');
  await key.close();
  assert.equal(await settled(key.closed), true, 'closed, a session says so');
  console.log('player lifecycle, ending and crossfade JS tests passed');
}
// The equalizer turns the sound down by its curve's highest point, which
// bands boosted side by side raise past either one, so a boost doesn't clip:
// once it fed the filters at full level and every boost broke up. Cuts alone,
// or turning it off, leave the level as it was; the chain ends in a limiter.
function checkEqualizer() {
  const nodes = [];
  const node = (kind, params) => {
    const n = { kind, outs: [], connect(to) { this.outs.push(to); }, disconnect() {} };
    for (const p of params) n[p] = { value: 0, setTargetAtTime(v) { this.value = v; } };
    nodes.push(n);
    return n;
  };
  context.AudioContext = class {
    constructor() { this.currentTime = 0; this.destination = node('destination', []); }
    resume() {}
    createGain() { const g = node('gain', ['gain']); g.gain.value = 1; return g; }
    createDynamicsCompressor() { return node('limiter', ['threshold', 'knee', 'ratio', 'attack', 'release']); }
    // A band boosts by its gain within half an octave of its frequency, a
    // shelf everything past it, and the two lowest overlap.
    createBiquadFilter() {
      const b = node('biquad', ['frequency', 'gain']);
      b.getFrequencyResponse = (hz, mag) => {
        const f = b.frequency.value;
        hz.forEach((h, k) => {
          const on = b.type === 'lowshelf' ? h < f * 2 : b.type === 'highshelf' ? h > f / 1.41 : h > f / 1.41 && h < f * 1.41;
          mag[k] = on ? Math.pow(10, b.gain.value / 20) : 1;
        });
      };
      return b;
    }
    createMediaElementSource(a) { return node('source', []); }
  };
  player.eq([5, 7, 0, 0, 0, -3]);
  const pre = nodes.find(n => n.kind === 'gain');
  assert.ok(Math.abs(pre.gain.value - Math.pow(10, -12 / 20)) < 1e-6, 'down by 5 + 7 dB where they overlap');
  const chain = [pre];
  while (chain.at(-1).outs.length && chain.length < 10) chain.push(chain.at(-1).outs[0]);
  assert.deepEqual(chain.slice(-2).map(n => n.kind), ['limiter', 'destination']);
  player.eq([-6, -3, 0, 0, 0, 0]);
  assert.equal(pre.gain.value, 1);
  player.eq([0, 0, 0, 12, 0, 0]);
  assert.ok(Math.abs(pre.gain.value - Math.pow(10, -12 / 20)) < 1e-6);
  player.eq(null);
  assert.equal(pre.gain.value, 1);
  assert.ok(nodes.filter(n => n.kind === 'biquad' && n.outs.length).every(b => b.gain.value === 0));
  console.log('equalizer headroom JS tests passed');
}
// FairPlay's /license fetch carries the track's AbortSignal and is aborted
// when the track is unloaded or replaced, without reporting an error for a
// track nobody plays anymore; the shared /cert is neither aborted nor
// fetched again for the next track.
async function checkLicenseAbort() {
  const fpElements = [];
  const events = [];
  const licenses = [];
  let certCalls = 0;
  const sessions = [];
  class WebKitMediaKeys {
    createSession() {
      const s = {
        listeners: {}, updates: 0,
        addEventListener(name, fn) { this.listeners[name] = fn; },
        update() { this.updates++; },
        close() { this.closed = true; },
      };
      sessions.push(s);
      return s;
    }
  }
  const ctx = vm.createContext({
    Hls, MediaKeySession, WebKitMediaKeys, AbortController, AbortSignal,
    location: { search: '?ks=com.apple.fps.1_0' },
    window: {}, navigator: {}, performance: { now: () => now },
    fetch: (url, options = {}) => {
      const u = String(url);
      if (u.startsWith('/event')) {
        events.push(JSON.parse(options.body));
        return Promise.resolve({ ok: true, status: 200 });
      }
      if (u.startsWith('/cert')) {
        certCalls++;
        return Promise.resolve({ ok: true, status: 200, arrayBuffer: () => Promise.resolve(new Uint8Array([1, 2, 3]).buffer) });
      }
      if (u.startsWith('/license')) {
        return new Promise((resolve, reject) => {
          licenses.push({ url: u, options, resolve });
          if (options.signal) {
            options.signal.addEventListener('abort', () => reject(Object.assign(new Error('aborted'), { name: 'AbortError' })));
          }
        });
      }
      throw new Error('unexpected fetch ' + u);
    },
    setInterval: () => 1, clearInterval() {}, setTimeout: () => 1, clearTimeout() {},
    document: { body: { append() {} }, createElement: () => {
      const el = {
        currentTime: 0, duration: 250, readyState: 1, paused: true, seeking: false,
        buffered: { length: 1, start: () => 0, end: () => 0 },
        handlers: {},
        addEventListener(name, fn) { this.handlers[name] = fn; },
        play() { this.paused = false; return Promise.resolve(); },
        pause() { this.paused = true; }, remove() {},
        webkitSetMediaKeys(mk) { this.webkitKeys = mk; },
        removeAttribute() {}, load() {},
      };
      fpElements.push(el);
      return el;
    } },
  });
  vm.runInContext(source, ctx);
  ctx.vinyl = ctx.window.vinyl;
  const player = ctx.window.vinyl;
  const uri = 'skd://0123456789abcdef';
  const initData = new ArrayBuffer(4 + uri.length * 2);
  new DataView(initData).setUint32(0, uri.length * 2, true);
  const u16 = new Uint16Array(initData, 4);
  for (let i = 0; i < uri.length; i++) u16[i] = uri.charCodeAt(i);
  const drain = async () => { for (let i = 0; i < 6; i++) await new Promise(setImmediate); };

  // Track 21 is unloaded mid-licence; a late licence answer for it is ignored.
  player.load(21);
  fpElements.at(-1).handlers.webkitneedkey({ initData });
  await drain();
  const s21 = sessions.at(-1);
  s21.listeners.webkitkeymessage({ message: new Uint8Array([9]).buffer });
  await drain();
  assert.equal(licenses.length, 1);
  assert.ok(licenses[0].options.signal, 'licence fetch has an AbortSignal');
  assert.equal(licenses[0].options.signal.aborted, false);
  player.unload(21);
  assert.equal(licenses[0].options.signal.aborted, true, 'unload aborts in-flight licence');
  assert.equal(s21.closed, true, 'unload closes key session');
  await drain();
  assert.equal(s21.updates, 0);
  assert.equal(events.filter(e => e.gen === 21 && e.type === 'error').length, 0, 'aborted licence reports no error');

  // Track 22 replaced by track 23 mid-licence aborts 22's request; /cert stays cached.
  player.load(22);
  fpElements.at(-1).handlers.webkitneedkey({ initData });
  await drain();
  sessions.at(-1).listeners.webkitkeymessage({ message: new Uint8Array([9]).buffer });
  await drain();
  assert.equal(licenses.length, 2);
  player.load(23);
  assert.equal(licenses[1].options.signal.aborted, true, 'loading next track aborts prior licence');
  await drain();
  assert.equal(events.filter(e => (e.gen === 22 || e.gen === 23) && e.type === 'error').length, 0);
  assert.equal(certCalls, 1, 'certificate is shared and cached, not refetched or aborted');
  player.unload(23);
  console.log('FairPlay licence abort JS tests passed');
}
checkEndings().then(checkEqualizer).then(checkLicenseAbort).catch(error => { console.error(error); process.exitCode = 1; });
