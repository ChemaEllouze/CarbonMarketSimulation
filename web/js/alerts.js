// Market alerts: circuit breaker, crash and bubble notices.
import { createAlertSound } from "./alert-sounds.js";
import { BUBBLE_MIN_TURNS, BUBBLE_THRESHOLD, describeBubble } from "./live-data.js";

export const CRASH_ALERT_DROP = 0.2;
export const CRASH_WINDOW = 10;
const MINIMUM_INTERVAL = 5000;
const BANNER_DURATION = 4500;

const PERCENT = new Intl.NumberFormat("en-GB", { maximumFractionDigits: 0 });

// Fall from the highest price of the last ten turns, as a fraction.
export function recentDrop(reports) {
  const prices = reports.slice(-CRASH_WINDOW).map(report => report.quote.price);
  const highest = Math.max(...prices);
  return highest > 0 ? 1 - prices.at(-1) / highest : 0;
}

// Returns the notice to show for the latest turn (circuit breaker, crash or bubble), or null.
export function detectAlert(reports) {
  if (reports.length === 0) {
    return null;
  }
  const drop = recentDrop(reports);
  if (drop >= CRASH_ALERT_DROP && recentDrop(reports.slice(-CRASH_WINDOW - 1, -1)) < CRASH_ALERT_DROP) {
    return { type: "crash", title: "Crash", message: `The price fell by ${PERCENT.format(drop * 100)}% in less than ${CRASH_WINDOW} turns.` };
  }
  const latest = reports.at(-1);
  const previous = reports.at(-2);
  if (latest?.isSuspended === true && previous?.isSuspended !== true) {
    return { type: "breaker", title: "Circuit breaker", message: "The price moved too much in one turn: trading is suspended (R31)." };
  }
  const bubble = describeBubble(reports);
  if (bubble.streak === BUBBLE_MIN_TURNS) {
    return {
      type: "bubble",
      title: "Bubble",
      message: `Price ${PERCENT.format(bubble.deviation)}% above the fundamental value, over ${BUBBLE_THRESHOLD * 100}% for ${BUBBLE_MIN_TURNS} turns.`,
    };
  }
  return null;
}

// Alert volume: noticeable, not annoying.
const ALERT_VOLUME = 0.35;
let audio = null;
// Sounds already computed, by type: each is built only once.
const buffers = new Map();

// Creates or wakes the sound output; Safari only allows it during a click or a key press.
function unlockSound() {
  audio ??= new AudioContext();
  if (audio.state === "suspended") {
    audio.resume();
  }
}

// Plays the sound of an alert type (bubble, crash, circuit breaker) built by
// alert-sounds.js. The sound is computed on first use, then kept.
function beep(type) {
  unlockSound();
  if (!buffers.has(type)) {
    const samples = createAlertSound(type, audio.sampleRate);
    const buffer = audio.createBuffer(1, samples.length, audio.sampleRate);
    buffer.copyToChannel(samples, 0);
    buffers.set(type, buffer);
  }
  const source = audio.createBufferSource();
  const volume = audio.createGain();
  source.buffer = buffers.get(type);
  volume.gain.value = ALERT_VOLUME;
  source.connect(volume).connect(audio.destination);
  source.start();
}

// Shows each new alert for a few seconds.
export function initializeAlerts() {
  const banner = document.querySelector(".market-alert");
  for (const event of ["pointerdown", "keydown"]) {
    document.addEventListener(event, () => {
      try {
        unlockSound();
      } catch {
        // No sound available: the banner is enough.
      }
    }, { once: true });
  }
  const lastShown = new Map();
  let timer = null;
  const clear = () => {
    clearTimeout(timer);
    banner.hidden = true;
  };
  return {
    clear,
    checkTurn(reports) {
      const alert = detectAlert(reports);
      const now = performance.now();
      if (alert === null || now - (lastShown.get(alert.type) ?? -Infinity) < MINIMUM_INTERVAL) {
        return;
      }
      lastShown.set(alert.type, now);
      banner.dataset.type = alert.type;
      banner.querySelector("strong").textContent = alert.title;
      banner.querySelector("span").textContent = alert.message;
      clear();
      banner.hidden = false;
      timer = setTimeout(clear, BANNER_DURATION);
      try {
        beep(alert.type);
      } catch {
        // No sound available: the banner is enough.
      }
    },
  };
}
