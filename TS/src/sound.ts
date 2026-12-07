let actx: AudioContext | null = null;
let unlocked = false;

export function ensureAudio() {
  unlocked = true;
  try {
    if (!actx) actx = new (window.AudioContext || (window as any).webkitAudioContext)();
    if (actx.state === "suspended") actx.resume().catch(() => {});
  } catch {}
}

window.addEventListener("pointerdown", ensureAudio, { once: true });
window.addEventListener("keydown", ensureAudio, { once: true });

export function beep(freq: number, dur: number, type: OscillatorType, gain: number, delay = 0) {
  if (!unlocked) return;
  try {
    ensureAudio();
    if (!actx) return;
    const t = actx.currentTime + delay;
    const o = actx.createOscillator();
    const g = actx.createGain();
    o.type = type;
    o.frequency.value = freq;
    g.gain.setValueAtTime(gain, t);
    g.gain.exponentialRampToValueAtTime(0.001, t + dur);
    o.connect(g);
    g.connect(actx.destination);
    o.start(t);
    o.stop(t + dur);
  } catch {}
}

export function sndPlace(sym: string) {
  if (sym === "X") beep(520, 0.12, "triangle", 0.14);
  else beep(340, 0.12, "triangle", 0.14);
}

export function sndWin() {
  [523, 659, 784, 1046].forEach((f, i) => beep(f, 0.16, "triangle", 0.13, i * 0.09));
}

export function sndLose() {
  [392, 330, 262].forEach((f, i) => beep(f, 0.18, "triangle", 0.12, i * 0.11));
}

export function sndDraw() {
  beep(440, 0.14, "triangle", 0.1);
  beep(440, 0.14, "triangle", 0.1, 0.16);
}

export function sndGood() {
  beep(880, 0.1, "triangle", 0.12);
}

export function sndBad() {
  beep(150, 0.18, "sawtooth", 0.08);
}

export function sndClick() {
  beep(700, 0.05, "square", 0.05);
}

export function sndJoin() {
  beep(523, 0.09, "triangle", 0.1);
  beep(784, 0.12, "triangle", 0.1, 0.08);
}

export function sndLetter() {
  beep(620, 0.06, "square", 0.06);
}
