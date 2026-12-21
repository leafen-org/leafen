// A huddle's sound: the microphone made into pieces of twenty milliseconds —
// none while nobody speaks —, and the others' played, each with how loud
// they are now.
import worklet from "./sound.worklet.js?url&no-inline";
import { VOICE, type Frame, type Lines } from "./lines";

export const canHear = () => typeof AudioEncoder !== "undefined" && typeof AudioDecoder !== "undefined" && typeof AudioWorkletNode !== "undefined";

const RATE = 48000;
// Under this a piece is silence, and this many silent ones are still sent
// after words, so their ends aren't cut.
const SILENCE = 0.006;
const TAIL = 20;

const loudness = (piece: Float32Array) => {
  let sum = 0;
  for (const one of piece) sum += one * one;
  return Math.sqrt(sum / piece.length);
};

export class Sounds {
  private context = new AudioContext({ sampleRate: RATE, latencyHint: "interactive" });
  // Whether the worklet is there: a voice may come before it is.
  private loaded = false;
  private ready = this.context.audioWorklet.addModule(worklet).then(() => void (this.loaded = true));
  private people = new Map<string, { decoder: AudioDecoder; out: AudioWorkletNode; heard: number }>();
  private takers = new Map<number, () => void>();
  /** Whether what the microphone takes goes out. */
  muted = true;

  constructor(
    private lines: Lines,
    // Someone's loudness now: 0 for this person's own microphone.
    private loud: (from: number, level: number) => void,
  ) {
    navigator.mediaDevices.addEventListener("devicechange", this.looked);
  }

  /** Starts the sound: a browser lets it only after a press. */
  async wake() {
    await this.ready;
    if (this.context.state !== "running") await this.context.resume();
  }

  /** Sends a track's sound as a kind, in place of the one sent before. */
  async send(kind: number, track: MediaStreamTrack | null) {
    this.takers.get(kind)?.();
    this.takers.delete(kind);
    if (!track) return;
    await this.ready;
    const from = this.context.createMediaStreamSource(new MediaStream([track]));
    const mic = new AudioWorkletNode(this.context, "huddle-mic", { numberOfOutputs: 1 });
    const encoder = new AudioEncoder({ output: (chunk) => this.lines.sound(kind, chunk.timestamp / 1000, chunk), error: () => undefined });
    encoder.configure({ codec: "opus", sampleRate: RATE, numberOfChannels: 1, bitrate: kind === VOICE ? 32_000 : 96_000 });
    let quiet = 0;
    mic.port.onmessage = ({ data }: MessageEvent<Float32Array>) => {
      const level = loudness(data);
      if (kind === VOICE) {
        this.loud(0, this.muted ? 0 : level);
        if (this.muted) return;
      }
      quiet = level < SILENCE ? quiet + 1 : 0;
      if (quiet > TAIL || encoder.state !== "configured") return;
      const piece = new AudioData({ format: "f32-planar", sampleRate: RATE, numberOfFrames: data.length, numberOfChannels: 1, timestamp: Date.now() * 1000, data: data as Float32Array<ArrayBuffer> });
      encoder.encode(piece);
      piece.close();
    };
    // Joined to the output in silence, or some browsers never run it.
    const still = this.context.createGain();
    still.gain.value = 0;
    from.connect(mic).connect(still).connect(this.context.destination);
    this.takers.set(kind, () => {
      from.disconnect();
      mic.port.onmessage = null;
      mic.disconnect();
      still.disconnect();
      if (encoder.state !== "closed") encoder.close();
    });
  }

  hear(frame: Frame) {
    const key = `${frame.from}:${frame.kind}`;
    let one = this.people.get(key);
    if (!one) {
      if (!this.loaded || this.context.state !== "running") return;
      const out = new AudioWorkletNode(this.context, "huddle-voice", { numberOfInputs: 0, outputChannelCount: [1] });
      out.connect(this.context.destination);
      const decoder = new AudioDecoder({
        output: (sound) => {
          const piece = new Float32Array(sound.numberOfFrames);
          sound.copyTo(piece, { planeIndex: 0, format: "f32-planar" });
          sound.close();
          if (frame.kind === VOICE) this.loud(frame.from, loudness(piece));
          out.port.postMessage(piece, [piece.buffer]);
        },
        error: () => undefined,
      });
      decoder.configure({ codec: "opus", sampleRate: RATE, numberOfChannels: 1 });
      one = { decoder, out, heard: 0 };
      this.people.set(key, one);
    }
    if (one.decoder.state === "configured") one.decoder.decode(new EncodedAudioChunk({ type: "key", timestamp: frame.at * 1000, data: frame.data }));
  }

  /** Those who left are heard no more. */
  keep(here: Set<number>) {
    for (const [key, one] of this.people) {
      if (here.has(Number(key.split(":")[0]))) continue;
      one.out.disconnect();
      if (one.decoder.state !== "closed") one.decoder.close();
      this.people.delete(key);
    }
  }

  /** Plays through another speaker, where the browser can. */
  async through(speaker: string) {
    this.speaker = speaker;
    await this.play(speaker);
  }
  private speaker = "";
  private async play(speaker: string) {
    await (this.context as AudioContext & { setSinkId?: (id: string) => Promise<void> }).setSinkId?.(speaker);
  }

  // The speaker picked was pulled out: the computer's own plays until it is
  // back.
  private looked = async () => {
    if (!this.speaker) return;
    const devices = await navigator.mediaDevices.enumerateDevices().catch(() => []);
    const here = devices.some((one) => one.kind === "audiooutput" && one.deviceId === this.speaker);
    await this.play(here ? this.speaker : "").catch(() => undefined);
  };

  close() {
    navigator.mediaDevices.removeEventListener("devicechange", this.looked);
    for (const stop of this.takers.values()) stop();
    this.keep(new Set());
    void this.context.close();
  }
}
