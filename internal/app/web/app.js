import * as mic from './mic.js';

const $ = (id) => document.getElementById(id);
let state = null;
let online = true;
let micError = '';
let browserMics = [];
let nativeMics = [];
let speakers = [];

const set = (el, text) => { if (el.textContent !== text) el.textContent = text; };
/** Like set, with the names between asterisks in bold: things to look for in Pureplay. */
const setBold = (el, text) => {
  if (el.dataset.text === text) return;
  el.dataset.text = text;
  el.replaceChildren(...bold(text));
};
const bold = (text) => text.split(/\*([^*]+)\*/).map((part, i) => i % 2 ? make('b', { textContent: part }) : part);
const cap = (s) => s.charAt(0).toUpperCase() + s.slice(1);
const make = (tag, props = {}, ...children) => { const el = Object.assign(document.createElement(tag), props); el.append(...children); return el; };

/** Returns what went wrong, or '' when it worked. */
async function act(what, more = {}) {
  try {
    const res = await fetch('/api/do', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ do: what, ...more }) });
    return res.ok ? '' : (await res.text()).trim();
  } catch {
    return 'Simcaddie is not running.';
  }
}

// Leaving this page would turn off the browser's microphone.
for (const a of document.querySelectorAll('footer a')) a.target = '_blank';

// ---- Pages ---------------------------------------------------------------

const page = () => {
  const want = location.hash.slice(2);
  return ['status', 'commands', 'distances', 'settings'].includes(want) ? want : 'status';
};

function render() {
  if (!state) return;
  const now = page();
  for (const el of document.querySelectorAll('main')) el.hidden = el.id !== now;
  for (const a of $('nav').children) {
    if (a.hash === `#/${now}`) a.setAttribute('aria-current', 'page'); else a.removeAttribute('aria-current');
  }
  renderAlert();
  ({ status: renderStatus, commands: renderCommands, distances: renderDistances, settings: renderSettings })[now]();
}

const usesBrowserMic = () => state.micChoice.browser || !state.nativeMic;

/** One line for the most important thing that needs doing. */
function renderAlert() {
  const micOff = !state.mic.ok && !state.micWaiting && state.mic.text !== 'Starting';
  const link = state.pureplay.link;
  const toSettings = ['Settings', () => { location.hash = '/settings'; }];
  const [text, label, go] =
    !online && isInstalling() ? ['Simcaddie is restarting with the new version. If it does not come back, start it again.'] :
    !online ? ['Simcaddie has stopped. Start it again to reconnect.'] :
    state.problem ? [state.problem] :
    state.speech.text ? [state.speech.text] :
    link === 'approve' ? ['Pureplay is asking about simcaddie. Choose *Aim and club*, then *Allow*.'] :
    link === 'refused' ? ['Pureplay did not approve simcaddie.', 'Ask again', () => act('connect')] :
    micError ? [micError, ...toSettings] :
    micOff ? [state.mic.text === 'Off' ? 'The microphone is off.' : `Microphone: ${state.mic.text}.`,
      ...(usesBrowserMic() && !mic.isLive() ? ['Start listening', startBrowserMic] : toSettings)] :
    state.sounds && state.speakerProblem ? [`Sounds: ${state.speakerProblem}.`, ...toSettings] :
    [];
  $('alert').hidden = !text;
  if (!text) return;
  setBold($('alert').firstElementChild, text);
  $('alertDo').hidden = !label;
  set($('alertDo'), label ?? '');
  $('alertDo').onclick = go;
}

/** A quiet line about a newer version, with a link to it. */
function renderNewer(el) {
  const newer = state.newer;
  el.hidden = !newer;
  if (!newer || el.dataset.version === newer.version) return; // keep focus on the link
  el.dataset.version = newer.version;
  el.replaceChildren(`Version ${newer.version} is available. `,
    make('a', { href: newer.url, target: '_blank', rel: 'noopener', textContent: 'See it on GitHub' }));
}

/** Whether the download is done and the new version is about to start. */
const isInstalling = () => state.install.running && state.install.percent === 100;

/** The button that installs the newer version, and how that is going. */
function renderInstall() {
  const { supported, round, running, percent, ready, problem } = state.install;
  const offered = supported && Boolean(state.newer);
  $('install').hidden = !offered;
  $('install').disabled = round || running;
  const text =
    !offered ? '' :
    isInstalling() ? 'Installing…' :
    running ? `Downloading: ${percent}%` :
    ready && round ? 'Ready. Finish the round first.' :
    round ? 'Finish the round first.' :
    installError || problem || (ready ? 'Ready.' : '');
  $('installText').hidden = !text;
  $('installText').className = !running && !round && (installError || problem) ? 'bad' : '';
  set($('installText'), text);
}

// ---- Status --------------------------------------------------------------

function renderStatus() {
  const wake = cap(state.wake);
  const last = state.history[0];
  const [kind, lead, big, line] =
    state.paused ? ['paused', 'Not listening', 'Paused', state.micWaiting || state.micTest ? 'Choose Resume to continue.' : `Say “${wake}, wake up”, or choose Resume.`] :
    !state.speech.ok && !state.speech.text ? ['none', 'One moment', 'Starting', 'Loading speech recognition.'] :
    state.followUp ? ['none', 'Go on', `${wake}…`, 'Say a command, such as “driver”.'] :
    last ? [last.state, last.said === 'clicked on the page' ? 'You chose' : `Heard “${last.said}”`, last.label || 'Sorry?', last.result] :
    state.micWaiting || state.micTest ? ['none', 'Not listening yet', 'Waiting', 'Commands work once Pureplay connects.'] :
    ['none', 'Say', `${wake}, use driver`, 'Or “mulligan”, “heat map” or “aim left”. See Commands for the full list.'];
  $('status').dataset.kind = kind;
  set($('lead'), lead);
  set($('big'), big);
  setBold($('line'), line);
  // As big as fits: the longest word sets the width, and long names wrap.
  const longest = Math.max(...big.split(' ').map((w) => w.length));
  $('big').style.setProperty('--size', `${Math.min(23, 165 / longest, big.length > 9 ? 14 : 23)}cqw`);
  set($('micText'), state.mic.text);
  $('micText').className = state.mic.ok || state.micWaiting ? '' : 'bad';
  set($('gameText'), state.pureplay.text);
  $('gameText').className = state.pureplay.ok ? '' : 'bad';
  set($('playerText'), state.player ? `${state.player}${state.club ? `, ${state.club}` : ''}` : 'Nobody yet');
  set($('pause'), state.paused ? 'Resume' : 'Pause');
  renderNewer($('statusNewer'));
  const earlier = state.history.slice(state.paused || state.followUp ? 0 : 1, 5);
  const key = JSON.stringify(earlier);
  if ($('history').dataset.key !== key) {
    $('history').dataset.key = key;
    $('history').replaceChildren(...earlier.map((e) => make('li', { className: e.state }, make('b', { textContent: e.label || `“${e.said}”` }), make('span', {}, ...bold(e.result)))));
  }
}
$('pause').onclick = () => act('pause', { on: !state.paused });

// ---- Commands ------------------------------------------------------------

const run = (name) => act('run', { name });
/** A list of [what to say, what it does, the command when that has more words in front]. */
function says(id, rows) {
  const key = JSON.stringify(rows);
  if ($(id).dataset.key === key) return; // keep focus while nothing changed
  $(id).dataset.key = key;
  $(id).replaceChildren(...rows.map(([say, does, name = say]) =>
    make('button', { onclick: () => run(name) }, make('span', { textContent: `“${cap(say)}”` }), make('small', { textContent: does }))));
}

let editing = null; // index into state.keys, -1 for a new one

function renderCommands() {
  set($('wakeTitle'), cap(state.wake));
  const bag = state.clubs;
  says('clubSay', [
    ['driver', 'Driver'],
    ...['use driver', 'using driver', 'switch to driver', 'give me the driver'].map((say) => [say, 'Driver', 'driver']),
    ['suggested club', 'Pureplay’s pick'],
  ]);
  set($('bagTitle'), bag.length ? 'Your clubs:' : 'Your clubs appear here once a Pureplay round starts.');
  says('bag', bag.map((c) => [c.say, c.name]));
  says('aimSay', [
    ['aim a little left', '2 yards left'], ['aim a little right', '2 yards right'],
    ['aim left', '5 yards left'], ['aim right', '5 yards right'],
    ['aim left ten yards', '10 yards left'], ['aim right ten yards', '10 yards right'],
    ['aim left ten feet', '10 feet left'], ['aim right ten feet', '10 feet right'],
    ['reset aim', 'Pureplay’s aim'],
  ]);
  says('restSay', [['go to sleep', 'Ignore everything'], ['wake up', 'Listen again']]);
  const key = JSON.stringify(state.keys);
  if ($('keys').dataset.key === key) return; // keep focus while nothing changed
  $('keys').dataset.key = key;
  $('keys').replaceChildren(...state.keys.map((k, i) => make('div', { className: 'key' },
    make('button', { className: 'run', onclick: () => run(k.phrases[0]) }, make('span', { textContent: k.phrases.map(cap).join(', or ') }), make('kbd', { textContent: k.name })),
    make('button', { className: 'edit', textContent: 'Edit', ariaLabel: `Edit ${k.phrases[0]}`, onclick: () => edit(i) }))));
}

function edit(i) {
  editing = i;
  const k = state.keys[i];
  $('keyForm').hidden = false;
  $('keyDelete').hidden = !k;
  $('keyPhrases').value = k?.phrases.join(', ') ?? '';
  $('keyKey').value = k?.name ?? '';
  $('keyError').hidden = true;
  $('keyForm').scrollIntoView({ block: 'nearest' });
  $('keyPhrases').focus();
}
function showError(id, text) {
  $(id).hidden = !text;
  set($(id), text);
  return !text;
}
$('keyAdd').onclick = () => edit(-1);
$('keyCancel').onclick = () => { $('keyForm').hidden = true; };
$('keyForm').onsubmit = async (e) => {
  e.preventDefault();
  const problem = await act('key.save', { index: editing, phrases: $('keyPhrases').value.split(','), key: $('keyKey').value });
  if (showError('keyError', problem)) $('keyForm').hidden = true;
};
$('keyDelete').onclick = () => { act('key.delete', { index: editing }); $('keyForm').hidden = true; };
$('keyDefaults').onclick = () => {
  if (confirm('Replace your shortcuts with the defaults?')) { act('key.defaults'); $('keyForm').hidden = true; }
};

// ---- Distances -----------------------------------------------------------

/** The kinds of clubs in each column, from the top. */
const clubColumns = [['Driver', 'Mini'], ['Wood', 'Hybrid'], ['Iron'], ['Wedge'], ['Other']];
/** Pureplay has no type for a mini driver, so only its name tells. */
const kindOf = ({ type, name }) => /^(Driver|Wood)/.test(type) && /\bmini/i.test(name) ? 'Mini' : type.match(/Driver$|^Wood|^Hybrid|^Iron|Wedge$/)?.[0] ?? 'Other';
const clubNumber = (club) => Number(club.type.match(/\d+$/)?.[0] ?? 0);
/** “7I” for “7 Iron”, and “PW” for “Pitching Wedge”. */
const shortName = (club) => club.name
  .replace(/(\d)\s+(wood|hybrid|iron)$/i, (_, n, kind) => n + kind[0].toUpperCase())
  .replace(/^(pitching|gap|sand|lob)\s+wedge$/i, (_, kind) => `${kind[0].toUpperCase()}W`);

function carryField(club) {
  const input = make('input', { type: 'number', min: 1, max: 400, inputMode: 'numeric', autocomplete: 'off', ariaLabel: `${club.name}, yards` });
  input.dataset.id = club.id;
  input.onchange = async () => {
    const problem = input.validity.badInput ? 'Enter a number of yards.' : await act('carry', { name: club.id, yards: Math.round(Number(input.value)) });
    showError('carryError', problem && `${club.name}: ${problem}`);
  };
  return make('label', {}, make('span', { textContent: shortName(club) }), input);
}

function renderDistances() {
  const clubs = state.carry;
  $('carryNone').hidden = clubs.length > 0;
  const key = JSON.stringify(clubs.map((c) => [c.id, c.type, c.name, c.owner]));
  if ($('carries').dataset.key !== key) {
    $('carries').dataset.key = key;
    const owners = [...new Set(clubs.map((c) => c.owner))];
    const shared = owners.length > 1;
    $('carries').replaceChildren(...owners.flatMap((owner) => {
      const columns = clubColumns.flatMap((kinds) => {
        const some = kinds.flatMap((kind) => clubs.filter((c) => c.owner === owner && kindOf(c) === kind).sort((a, b) => clubNumber(a) - clubNumber(b)));
        return some.length ? [make('div', {}, ...some.map(carryField))] : [];
      });
      const bag = make('div', { className: 'bag' }, ...columns);
      return shared ? [make('h2', { textContent: owner }), bag] : [bag];
    }));
  }
  for (const input of $('carries').querySelectorAll('input')) {
    const { yards } = clubs.find((c) => c.id === input.dataset.id);
    if (input !== document.activeElement && $('carryError').hidden) input.value = yards || '';
  }
}

// ---- Settings ------------------------------------------------------------

const remembered = {
  get: () => { try { return localStorage.getItem('mic') ?? ''; } catch { return ''; } },
  set: (id) => { try { localStorage.setItem('mic', id); } catch { /* the choice just is not kept */ } },
};

async function loadMics() {
  browserMics = await mic.list();
  nativeMics = await (await fetch('/api/mics')).json();
  render();
}

async function loadSpeakers() {
  const { supported, names } = await (await fetch('/api/speakers')).json();
  $('speakerChoice').hidden = !supported;
  speakers = names;
  render();
}

function fill(select, options, value) {
  const key = JSON.stringify(options);
  if (select.dataset.key !== key) {
    select.dataset.key = key;
    select.replaceChildren(...options.map(([v, text]) => new Option(text, v)));
  }
  select.value = value;
}

$('meter').append(...Array.from({ length: 10 }, () => make('i')));

// Typed and not saved yet, so keep it even when the focus moves to Save.
let wakeTyped = false;
let addressTyped = false;

function renderSettings() {
  const { name, browser } = state.micChoice;
  if (state.nativeMic) {
    const names = name && !nativeMics.includes(name) ? [name, ...nativeMics] : nativeMics;
    fill($('mic'), [['', 'Default microphone'], ...names.map((n) => [`w:${n}`, n]), ['browser', 'This web page’s microphone']],
      browser ? 'browser' : name ? `w:${name}` : '');
  } else {
    const id = remembered.get();
    fill($('mic'), [['', 'Default microphone'], ...browserMics.map((m) => [m.id, m.name])], browserMics.some((m) => m.id === id) ? id : '');
  }
  $('browserMic').hidden = !usesBrowserMic();
  set($('browserMic'), mic.isLive() ? 'Stop listening' : 'Start listening');
  $('testMic').hidden = usesBrowserMic() || state.pureplay.link === 'connected';
  set($('testMic'), state.micTest ? 'Stop test' : 'Test microphone');
  set($('micHelp'),
    usesBrowserMic() ? 'Keep this page open while you play, or the microphone stops.' :
    state.micTest ? 'The bars should move when you talk. Commands are ignored during the test.' :
    state.micWaiting ? 'The microphone is off until Pureplay connects.' :
    'The bars should move when you talk.');
  [...$('meter').children].forEach((el, i) => { el.className = i < state.level ? 'on' : ''; });
  if (!wakeTyped) $('wake').value = cap(state.wake);
  const { addr, fixed } = state.pureplayChoice;
  if (!addressTyped) $('pureplay').value = addr;
  $('pureplay').readOnly = $('pureplaySave').disabled = fixed; // read-only, because a disabled one cannot be clicked
  $('pureplayFixed').hidden = !fixed || document.activeElement !== $('pureplay');
  set($('pureplayText'), state.pureplay.text);
  $('pureplayText').className = state.pureplay.ok ? 'on' : ['approve', 'refused', 'connected'].includes(state.pureplay.link) ? 'bad' : '';
  $('sounds').checked = state.sounds;
  set($('version'), state.version.includes('dev') ? `Development version ${state.version}.` : `Version ${state.version}.`);
  renderNewer($('settingsNewer'));
  renderInstall();
  $('checkUpdates').checked = state.checkUpdates;
  const names = state.speaker && !speakers.includes(state.speaker) ? [state.speaker, ...speakers] : speakers;
  fill($('speaker'), [['', 'Default output device'], ...names.map((n) => [n, n])], state.speaker);
  if (state.speakerProblem) speakerError = ''; // or it would show again once the device is back
  showError('speakerError', state.speakerProblem ? `${state.speakerProblem}. Reconnect it or choose another one.` : speakerError);
}
$('mic').onchange = async () => {
  const v = $('mic').value;
  if (state.nativeMic) {
    mic.stop();
    micError = '';
    act('mic', { on: v === 'browser', name: v.startsWith('w:') ? v.slice(2) : '' });
  } else {
    remembered.set(v);
    if (mic.isLive()) await startBrowserMic();
  }
};
$('browserMic').onclick = () => {
  if (!mic.isLive()) return startBrowserMic();
  mic.stop();
  render();
};
$('testMic').onclick = () => act('mic.test', { on: !state.micTest });
$('wakeForm').onsubmit = async (e) => {
  e.preventDefault();
  const name = $('wake').value;
  if (!showError('wakeError', await act('wake', { name }))) return;
  wakeTyped = $('wake').value !== name; // more may have been typed meanwhile
  $('wake').blur();
  render();
};
$('wake').oninput = () => { wakeTyped = true; };
$('pureplayForm').onsubmit = async (e) => {
  e.preventDefault();
  const name = $('pureplay').value;
  if (!showError('pureplayError', await act('pureplay', { name }))) return;
  addressTyped = $('pureplay').value !== name; // more may have been typed meanwhile
  $('pureplay').blur();
  render();
};
$('pureplay').oninput = () => { addressTyped = true; };
$('pureplay').onfocus = $('pureplay').onblur = render; // shows why it cannot be changed
$('sounds').onchange = () => act('sounds', { on: $('sounds').checked });
$('checkUpdates').onchange = () => act('updates', { on: $('checkUpdates').checked });

let installError = ''; // why the last click did nothing
$('install').onclick = async () => {
  installError = await act('install');
  render();
};

let speakerError = ''; // from the last test
let speakerSaved; // so that a test uses the device that was just chosen
$('speaker').onchange = async () => {
  speakerSaved = act('speaker', { name: $('speaker').value });
  speakerError = await speakerSaved;
  render();
};
$('testSpeaker').onclick = async () => {
  await speakerSaved;
  try {
    const res = await fetch('/api/speakers/test', { method: 'POST' });
    speakerError = res.ok ? '' : (await res.text()).trim();
    await loadSpeakers();
  } catch {
    speakerError = 'Simcaddie is not running.';
  }
  render();
};

async function loadStartup() {
  const { supported, on, problem } = await (await fetch('/api/startup')).json();
  $('startupSection').hidden = !supported;
  $('startup').checked = on;
  return problem;
}
const openStartup = async () => showError('startupError', await loadStartup());
$('startup').onchange = async () => {
  const box = $('startup');
  box.disabled = true;
  let problem = 'Simcaddie is not running.';
  try {
    const res = await fetch('/api/startup', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ on: box.checked }) });
    problem = res.ok ? '' : (await res.text()).trim();
    problem = await loadStartup() || problem;
  } catch {
    box.checked = !box.checked;
  }
  box.disabled = false;
  showError('startupError', problem);
};

async function startBrowserMic() {
  micError = '';
  const stopped = (why) => { micError = why; render(); };
  const saved = state.nativeMic ? '' : remembered.get();
  try {
    await mic.start(saved, stopped).catch(async (err) => {
      if (!saved || !err.missing) throw err;
      remembered.set('');
      await mic.start('', stopped);
    });
    await loadMics();
  } catch (err) {
    micError = err.message;
  }
  render();
}

// ---- Live state ----------------------------------------------------------

const events = new EventSource('/api/events');
events.onmessage = ({ data }) => {
  const old = state?.version;
  state = JSON.parse(data);
  if (old && old !== state.version) return location.reload(); // this page is from the version before
  online = true;
  render();
};
events.onerror = () => { online = false; render(); };
addEventListener('hashchange', () => { scrollTo(0, 0); if (state && location.hash === '#/settings') { loadMics(); loadSpeakers(); openStartup(); } render(); });
navigator.mediaDevices?.addEventListener('devicechange', () => { loadMics(); loadSpeakers(); });
loadMics();
loadSpeakers();
openStartup();
