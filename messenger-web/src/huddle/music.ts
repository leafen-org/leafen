// The music a huddle plays to the one person waiting in it, as Slack's does:
// tunes made here note by note (no recording ships), soft, through the
// speaker the huddle uses, stopped as someone comes.

/** The tunes, by the name a person picks them by. */
export const TUNES = ["smooth_jazz", "subway_music", "whistle_tune", "nature_meditation"] as const;
export type Tune = (typeof TUNES)[number];
export const isTune = (name: string): name is Tune => (TUNES as readonly string[]).includes(name);

// A note's pitch from its MIDI number.
const hz = (note: number) => 440 * 2 ** ((note - 69) / 12);

// What each tune plays on one beat: its chords as MIDI notes, a bar to a chord.
type Beat = (play: Play, beat: number, at: number, length: number) => void;
type Play = {
  tone: (note: number, at: number, hold: number, o?: { wave?: OscillatorType; loud?: number; attack?: number; bright?: number; wobble?: number }) => void;
  tick: (at: number, loud: number) => void;
};
const jazz = [[55, 58, 62, 65], [48, 52, 55, 58, 62], [53, 57, 60, 64], [50, 53, 57, 60]];
const subway = [[57, 60, 64, 67], [53, 57, 60, 64], [55, 59, 62, 65], [52, 55, 59, 62]];
const bath = [[48, 55, 62, 67], [45, 52, 59, 64], [41, 48, 55, 60], [43, 50, 57, 62]];
// The whistled tune: a note (0 rests) to each half beat, over four bars.
const whistle = [72, 0, 74, 76, 79, 0, 76, 74, 72, 0, 69, 72, 74, 0, 0, 0, 72, 0, 74, 76, 79, 0, 81, 79, 76, 0, 74, 72, 72, 0, 0, 0];

const TEMPO: Record<Tune, number> = { smooth_jazz: 84, subway_music: 112, whistle_tune: 96, nature_meditation: 40 };
const BEATS: Record<Tune, Beat> = {
  smooth_jazz: (play, beat, at, length) => {
    const chord = jazz[Math.floor(beat / 4) % jazz.length]!;
    const swing = length * 0.66;
    if (beat % 4 === 0 || beat % 4 === 1) for (const note of chord) play.tone(note + 12, at + (beat % 4 === 1 ? swing : 0), length * 1.6, { loud: 0.05, bright: 1800 });
    play.tone(chord[(beat * 3) % chord.length]! - 12, at, length * 0.9, { wave: "triangle", loud: 0.12, bright: 600 });
    play.tick(at, 0.025);
    play.tick(at + swing, 0.015);
  },
  subway_music: (play, beat, at, length) => {
    const chord = subway[Math.floor(beat / 4) % subway.length]!;
    for (let half = 0; half < 2; half++) play.tone(chord[(beat * 2 + half) % chord.length]! + 12, at + (half * length) / 2, length * 0.45, { wave: "triangle", loud: 0.05, bright: 2400 });
    if (beat % 2 === 0) play.tone(chord[0]! - 12, at, length * 1.8, { wave: "sine", loud: 0.12 });
  },
  whistle_tune: (play, beat, at, length) => {
    for (let half = 0; half < 2; half++) {
      const note = whistle[(beat * 2 + half) % whistle.length]!;
      if (note) play.tone(note, at + (half * length) / 2, length * 0.5, { loud: 0.05, attack: 0.04, wobble: 5 });
    }
    if (beat % 4 === 0) for (const note of jazz[(beat / 4) % jazz.length]!) play.tone(note, at, length * 3.8, { loud: 0.025, attack: 0.3, bright: 900 });
  },
  nature_meditation: (play, beat, at, length) => {
    if (beat % 2 === 0) for (const note of bath[(beat / 2) % bath.length]!) play.tone(note, at, length * 3, { loud: 0.03, attack: length, bright: 700 });
    if (beat % 3 === 1) play.tone(bath[beat % bath.length]![3]! + 12, at, length * 2.5, { loud: 0.02, attack: 0.01 });
  },
};

export class Music {
  private context = new AudioContext();
  private out = this.context.createGain();
  private timer = 0;
  private beat = 0;
  private due = 0;

  constructor(
    public tune: Tune,
    speaker?: string,
  ) {
    this.out.gain.value = 0.9;
    this.out.connect(this.context.destination);
    if (speaker) void (this.context as AudioContext & { setSinkId?: (id: string) => Promise<void> }).setSinkId?.(speaker).catch(() => undefined);
    this.play(tune);
  }

  private readonly sound: Play = {
    tone: (note, at, hold, o = {}) => {
      const { context } = this;
      const tone = context.createOscillator();
      const loud = context.createGain();
      const soft = context.createBiquadFilter();
      tone.type = o.wave ?? "sine";
      tone.frequency.value = hz(note);
      if (o.wobble) {
        const wobble = context.createOscillator();
        const depth = context.createGain();
        wobble.frequency.value = o.wobble;
        depth.gain.value = hz(note) * 0.01;
        wobble.connect(depth).connect(tone.frequency);
        wobble.start(at);
        wobble.stop(at + hold + 0.2);
      }
      soft.type = "lowpass";
      soft.frequency.value = o.bright ?? 3000;
      const attack = o.attack ?? 0.01;
      loud.gain.setValueAtTime(0, at);
      loud.gain.linearRampToValueAtTime(o.loud ?? 0.05, at + attack);
      loud.gain.exponentialRampToValueAtTime(0.0001, at + attack + hold);
      tone.connect(soft).connect(loud).connect(this.out);
      tone.start(at);
      tone.stop(at + attack + hold + 0.05);
    },
    tick: (at, loudness) => {
      const { context } = this;
      const noise = context.createBuffer(1, Math.floor(context.sampleRate * 0.06), context.sampleRate);
      const data = noise.getChannelData(0);
      for (let i = 0; i < data.length; i++) data[i] = (Math.random() * 2 - 1) * (1 - i / data.length);
      const source = context.createBufferSource();
      const high = context.createBiquadFilter();
      const loud = context.createGain();
      source.buffer = noise;
      high.type = "highpass";
      high.frequency.value = 6000;
      loud.gain.value = loudness;
      source.connect(high).connect(loud).connect(this.out);
      source.start(at);
    },
  };

  /** Another tune, from its first beat. */
  play(tune: Tune) {
    this.tune = tune;
    window.clearInterval(this.timer);
    this.beat = 0;
    this.due = this.context.currentTime + 0.1;
    // A little ahead, a beat at a time, so a busy page doesn't stumble it.
    this.timer = window.setInterval(() => {
      const length = 60 / TEMPO[this.tune];
      while (this.due < this.context.currentTime + 0.4) {
        BEATS[this.tune](this.sound, this.beat, this.due, length);
        this.beat++;
        this.due += length;
      }
    }, 100);
  }

  stop() {
    window.clearInterval(this.timer);
    const now = this.context.currentTime;
    this.out.gain.setValueAtTime(this.out.gain.value, now);
    this.out.gain.linearRampToValueAtTime(0, now + 0.3);
    window.setTimeout(() => void this.context.close(), 400);
  }
}
