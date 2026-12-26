// The page works without this. It makes the button download the file itself, and plays the demo.
const $ = (id) => document.getElementById(id);

async function findDownload() {
  const res = await fetch('https://api.github.com/repos/dkoshkin/simcaddie/releases/latest');
  if (!res.ok) return;
  const release = await res.json();
  const file = release.assets.find((a) => a.name.endsWith('_windows_amd64.exe'));
  if (!file) return;
  $('download').href = file.browser_download_url;
  $('size').textContent = `${Math.round(file.size / 1e6)} MB`;
}
findDownload().catch(() => {}); // the button already opens the release's page

// The demo. Everything in the drawing follows from t, the position in the sound in seconds.
const end = 11;
const flight = 1.7; // seconds
const calm = matchMedia('(prefers-reduced-motion: reduce)');
const steps = [...$('steps').children].map((li) => ({
  li, at: Number(li.dataset.at), done: Number(li.dataset.done), says: li.querySelector('q')?.textContent,
}));
const [club, aim, hit, mulligan] = steps;

/** How far a change is at time t, from 0 to 1. */
function progress(t, from, length) {
  const p = Math.min(1, Math.max(0, (t - from) / length));
  return calm.matches ? Number(t >= from) : p;
}

/** Where a point in yards is in the drawing: to the right, up, and away from the tee. */
function project(right, up, away) {
  const scale = 2100 / (away + 25);
  return { x: 600 + right * scale, y: 246 + (4.17 - up) * scale, scale };
}

/** The ball in its flight, starting toward the aim and curving into the pond. */
const ballAt = (p) => project(-5 * p + 28 * p * p, 40 * p * (1 - p), 140 * p);

function draw(t) {
  $('club').textContent = t >= club.done ? '7 iron' : '8 iron';
  $('club').classList.toggle('new', t >= club.done);

  const moved = progress(t, aim.done, 0.4);
  const target = 600 - 60 * moved * (2 - moved); // 5 yards at the green
  $('aim').setAttribute('x2', target);
  $('target').setAttribute('cx', target);

  const again = t >= mulligan.done;
  const p = again ? 0 : progress(t, hit.at, flight);
  const ball = ballAt(p);
  $('ball').setAttribute('cx', ball.x);
  $('ball').setAttribute('cy', ball.y);
  $('ball').setAttribute('r', 9 - 5 * p);
  const trail = [];
  for (let i = 0; i <= 40 * p; i++) {
    const { x, y } = ballAt(i / 40);
    trail.push(`${x},${y}`);
  }
  $('trail').setAttribute('points', p ? trail.join(' ') : '');

  const ripple = again ? 0 : progress(t, hit.at + flight, 0.6);
  $('ball').setAttribute('opacity', ripple ? 0 : 1);
  $('splash').setAttribute('opacity', ripple && 1 - 0.5 * ripple);
  $('splash').setAttribute('cx', ballAt(1).x);
  $('splash').setAttribute('cy', ballAt(1).y);
  $('splash').setAttribute('rx', 8 + 34 * ripple);
  $('splash').setAttribute('ry', 2 + 6 * ripple);

  const now = steps.findLast((s) => t >= s.at);
  $('caption').textContent = now?.says ? `“${now.says}”` : '';
  for (const s of steps) s.li.classList.toggle('now', s === now);
}

let sound = null;
let silent = false; // the sound is over, does not load or got stuck, so a clock takes its place
let playing = false;
let t = 0;
let last = 0; // when t last moved, in milliseconds

function frame() {
  if (!playing) return;
  const ms = performance.now();
  if (silent) {
    t += (ms - last) / 1000;
    last = ms;
  } else if (sound.currentTime !== t) {
    t = sound.currentTime;
    last = ms;
  } else if (sound.ended || ms - last > 2000) {
    goSilent();
  }
  if (t >= end) return stop(end);
  draw(t);
  requestAnimationFrame(frame);
}

function goSilent() {
  silent = true;
  last = performance.now();
  sound.pause();
}

function stop(at) {
  playing = false;
  t = at;
  sound.pause();
  $('play').textContent = t >= end ? 'Play again' : 'Play';
  draw(t);
}

function play() {
  sound ??= new Audio('demo.wav');
  if (t >= end) {
    t = sound.currentTime = 0;
    silent = false;
  }
  playing = true;
  last = performance.now();
  $('play').textContent = 'Pause';
  if (!silent) {
    sound.play().catch((err) => {
      if (err.name !== 'AbortError') goSilent(); // that one is a pause before it started
    });
  }
  requestAnimationFrame(frame);
}

$('play').hidden = false;
$('demo').classList.add('live');
$('play').onclick = $('stage').onclick = () => (playing ? stop(t) : play());
draw(0);
