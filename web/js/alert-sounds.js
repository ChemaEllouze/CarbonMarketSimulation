// Sounds of the three market alerts, inspired by finance, without any audio file.
// Each one is computed into a Float32Array (values from −1 to 1) played by alerts.js.
//   - bubble: a cash register “ka-ching” (easy money);
//   - crash: a tumbling stock ticker, then a thud when the price hits the bottom;
//   - circuit breaker: the electric bell that opens and closes a trading session.
// sampleRate is the number of samples per second.
const TAU = 2 * Math.PI;

// Length of each sound, in seconds.
export const ALERT_SECONDS = Object.freeze({ bubble: 1.2, crash: 1.5, breaker: 1.7 });
// Peak level of each sound: the bell is softer because it lasts longer.
const PEAKS = Object.freeze({ bubble: 0.8, crash: 0.8, breaker: 0.6 });

// Deterministic noise (LCG): the same sound every time.
function createNoise(seed) {
  let state = seed >>> 0;
  return () => {
    state = (Math.imul(state, 1664525) + 1013904223) >>> 0;
    return state / 2 ** 31 - 1;
  };
}

// Fades the start and end to avoid clicks.
function fadeEdges(samples, sampleRate) {
  const fade = Math.round(0.004 * sampleRate);
  const tail = Math.round(0.08 * sampleRate);
  for (let index = 0; index < samples.length; index += 1) {
    const fromEnd = samples.length - 1 - index;
    samples[index] *= Math.min(1, index / fade, fromEnd / tail);
  }
  return samples;
}

// Scales the loudest point of the sound to peak.
function normalize(samples, peak) {
  let loudest = 0;
  for (const value of samples) {
    loudest = Math.max(loudest, Math.abs(value));
  }
  if (loudest > 0) {
    for (let index = 0; index < samples.length; index += 1) {
      samples[index] = (samples[index] / loudest) * peak;
    }
  }
  return samples;
}

// Adds a bell struck at the given times (seconds). Each partial is a sine whose
// volume jumps at each strike, then decays exponentially.
// partials: [ratio to frequency, strength, decay time in seconds].
function addBell(samples, sampleRate, frequency, partials, strikes, level) {
  const strikeIndexes = new Set(strikes.map(time => Math.round(time * sampleRate)));
  for (const [ratio, strength, decay] of partials) {
    const step = (TAU * frequency * ratio) / sampleRate;
    const fall = Math.exp(-1 / (decay * sampleRate));
    let envelope = 0;
    for (let index = 0; index < samples.length; index += 1) {
      envelope *= fall;
      if (strikeIndexes.has(index)) {
        envelope += 1;
      }
      if (envelope > 1e-4) {
        samples[index] += level * strength * envelope * Math.sin(step * index);
      }
    }
  }
}

// Adds a short dry noise (mechanical click) at start, high-passed by taking the
// difference between two samples.
function addNoiseBurst(samples, sampleRate, start, decay, level, noise) {
  const first = Math.round(start * sampleRate);
  const last = Math.min(samples.length, first + Math.round(decay * 6 * sampleRate));
  let previous = 0;
  for (let index = first; index < last; index += 1) {
    const age = (index - first) / sampleRate;
    const value = noise();
    samples[index] += level * Math.exp(-age / decay) * (value - previous);
    previous = value;
  }
}

// Adds a very short note (a ticker “tick”) at start.
function addBlip(samples, sampleRate, start, frequency, decay, level) {
  const first = Math.round(start * sampleRate);
  const last = Math.min(samples.length, first + Math.round(decay * 6 * sampleRate));
  for (let index = first; index < last; index += 1) {
    const age = (index - first) / sampleRate;
    samples[index] += level * Math.exp(-age / decay) * Math.sin(TAU * frequency * age);
  }
}

// Bubble: the drawer slams (two dry noises), two bright bells ring, then coins
// jingle, more and more rarely.
export function createCashRegister(sampleRate) {
  const samples = new Float32Array(Math.round(ALERT_SECONDS.bubble * sampleRate));
  const noise = createNoise(2006);
  addNoiseBurst(samples, sampleRate, 0, 0.008, 0.9, noise);
  addNoiseBurst(samples, sampleRate, 0.045, 0.012, 0.7, noise);
  const bell = [[1, 1, 0.55], [2, 0.45, 0.35], [2.76, 0.3, 0.25], [5.4, 0.12, 0.12]];
  addBell(samples, sampleRate, 1567.98, bell, [0.09], 0.5);
  addBell(samples, sampleRate, 2093, bell, [0.115], 0.4);
  const coins = [[0.2, 3520], [0.27, 4186], [0.31, 3951], [0.4, 4699], [0.52, 3729], [0.68, 4435]];
  coins.forEach(([start, frequency], rank) => {
    addBlip(samples, sampleRate, start, frequency, 0.03, 0.22 * 0.85 ** rank);
  });
  return normalize(fadeEdges(samples, sampleRate), PEAKS.bubble);
}

// Crash: ticker ticks get lower and closer together, then a thud falls from 70 to
// 35 Hz as the price hits the bottom.
export function createTickerCrash(sampleRate) {
  const samples = new Float32Array(Math.round(ALERT_SECONDS.crash * sampleRate));
  let time = 0;
  let gap = 0.075;
  while (time < 0.85) {
    const progress = time / 0.85;
    addBlip(samples, sampleRate, time, 1760 * 2 ** (-2.5 * progress), 0.012, 0.5);
    time += gap;
    gap = Math.max(0.03, gap * 0.93);
  }
  const start = Math.round(0.88 * sampleRate);
  let phase = 0;
  for (let index = start; index < samples.length; index += 1) {
    const age = (index - start) / sampleRate;
    phase += (TAU * (35 + 35 * Math.exp(-age / 0.15))) / sampleRate;
    // tanh adds harmonics, so the low note is audible on laptop speakers too.
    samples[index] += 0.9 * Math.exp(-age / 0.25) * Math.tanh(2.5 * Math.sin(phase));
  }
  addNoiseBurst(samples, sampleRate, 0.88, 0.02, 0.5, createNoise(2008));
  return normalize(fadeEdges(samples, sampleRate), PEAKS.crash);
}

// Circuit breaker: an electric trading bell struck 16 times in one second, then
// ringing out. Its inharmonic partials are what makes it sound metallic.
export function createTradingBell(sampleRate) {
  const samples = new Float32Array(Math.round(ALERT_SECONDS.breaker * sampleRate));
  const strikes = Array.from({ length: 16 }, (_, rank) => rank / 16);
  const partials = [[1, 1, 0.5], [2.32, 0.5, 0.3], [4.25, 0.25, 0.18], [6.63, 0.12, 0.1]];
  addBell(samples, sampleRate, 1046.5, partials, strikes, 0.25);
  return normalize(fadeEdges(samples, sampleRate), PEAKS.breaker);
}

// Returns the sound of an alert type: "bubble", "crash" or "breaker".
export function createAlertSound(type, sampleRate) {
  const makers = { bubble: createCashRegister, crash: createTickerCrash, breaker: createTradingBell };
  if (!makers[type]) {
    throw new RangeError(`Unknown alert: ${type}`);
  }
  return makers[type](sampleRate);
}
