// A huddle's pictures: a camera or a shared screen made into frames in two
// sizes, as fast as the line bears, and the others' frames drawn.
import { CAMERA, SCREEN, type Frame, type Lines } from "./lines";

// The codecs frames go by, in the order they are tried; a frame says which.
const CODECS = ["vp8", "avc1.42E01F"];

export const canShow = () => typeof VideoEncoder !== "undefined" && typeof VideoDecoder !== "undefined";

async function codecHere(): Promise<number> {
  for (const [at, codec] of CODECS.entries()) {
    const { supported } = await VideoEncoder.isConfigSupported({ codec, width: 640, height: 360, bitrate: 500_000 }).catch(() => ({ supported: false }));
    if (supported) return at;
  }
  return -1;
}

/** Hands each frame of a track on, in a tab at the back too where the
 * browser can. */
function framesOf(track: MediaStreamTrack, take: (frame: VideoFrame) => void): () => void {
  const Processor = (window as { MediaStreamTrackProcessor?: new (from: { track: MediaStreamTrack }) => { readable: ReadableStream<VideoFrame> } }).MediaStreamTrackProcessor;
  if (Processor) {
    const reader = new Processor({ track }).readable.getReader();
    let on = true;
    void (async () => {
      while (on) {
        const { value, done } = await reader.read();
        if (done) return;
        take(value);
        value.close();
      }
    })();
    return () => {
      on = false;
      void reader.cancel();
    };
  }
  const video = document.createElement("video");
  video.muted = true;
  video.playsInline = true;
  video.srcObject = new MediaStream([track]);
  void video.play();
  let on = true;
  const next = () => {
    if (!on) return;
    if (video.videoWidth) {
      const frame = new VideoFrame(video, { timestamp: performance.now() * 1000 });
      take(frame);
      frame.close();
    }
    video.requestVideoFrameCallback(next);
  };
  video.requestVideoFrameCallback(next);
  return () => {
    on = false;
    video.srcObject = null;
  };
}

/** Sends one track's pictures until stopped. */
export class Shower {
  private encoders: (VideoEncoder | null)[] = [null, null];
  private whole = [true, true];
  private asked = [0, 0];
  private rate: number;
  private size = { width: 0, height: 0 };
  private codec = -1;
  private last = 0;
  private stopFrames: () => void;
  private tick: ReturnType<typeof setInterval>;

  constructor(
    private lines: Lines,
    private kind: typeof CAMERA | typeof SCREEN,
    track: MediaStreamTrack,
  ) {
    this.rate = kind === SCREEN ? 900_000 : 600_000;
    void codecHere().then((codec) => (this.codec = codec));
    this.stopFrames = framesOf(track, (frame) => this.take(frame));
    this.tick = setInterval(() => this.pace(), 500);
  }

  /** A whole picture of a size, for whoever came or fell behind. */
  ask(kind: number) {
    const at = kind === this.kind ? 0 : kind === this.kind + 1 ? 1 : -1;
    if (at < 0 || performance.now() - this.asked[at]! < 400) return;
    this.asked[at] = performance.now();
    this.whole[at] = true;
  }

  // The rate grows while answers come as fast as they ever did, and falls
  // as they begin to wait.
  private pace() {
    const { queued } = this.lines.flow;
    const most = this.kind === SCREEN ? 3_000_000 : 1_500_000;
    const next = queued > 80 ? this.rate * 0.7 : queued < 25 ? Math.min(most, this.rate * 1.1) : this.rate;
    if (Math.abs(next - this.rate) / this.rate < 0.05) return;
    this.rate = Math.max(120_000, next);
    this.shape();
  }

  private shape() {
    const encoder = this.encoders[0];
    if (!encoder || encoder.state !== "configured" || !this.size.width) return;
    const config = this.configOf(0);
    if (config.width !== this.width) this.whole[0] = true;
    this.width = config.width;
    encoder.configure(config);
  }
  private width = 0;

  private configOf(at: number): VideoEncoderConfig {
    const screen = this.kind === SCREEN;
    // The large picture's own size follows the rate; a screen keeps its
    // letters and gives up its pace instead.
    const wide = at === 1 ? (screen ? 640 : 320) : screen ? (this.rate > 500_000 ? 1920 : 1280) : this.rate > 800_000 ? 1280 : this.rate > 350_000 ? 960 : 640;
    const scale = Math.min(1, wide / Math.max(this.size.width, (this.size.height * 16) / 9));
    const even = (length: number) => Math.max(2, Math.round((length * scale) / 2) * 2);
    return {
      codec: CODECS[this.codec]!,
      width: even(this.size.width),
      height: even(this.size.height),
      bitrate: Math.round(at === 1 ? (screen ? 200_000 : 120_000) : this.rate),
      framerate: screen ? 15 : 30,
      latencyMode: "realtime",
      ...(CODECS[this.codec]!.startsWith("avc1") ? { avc: { format: "annexb" as const } } : {}),
    };
  }

  private take(frame: VideoFrame) {
    if (this.codec < 0) return;
    const now = performance.now();
    const { open, under, least } = this.lines.flow;
    if (!open || now - this.last < (this.kind === SCREEN ? 60 : 30)) return;
    this.last = now;
    if (frame.displayWidth !== this.size.width || frame.displayHeight !== this.size.height) {
      // Turned on its side, or another window: both sizes are made anew.
      this.size = { width: frame.displayWidth, height: frame.displayHeight };
      for (const one of this.encoders) if (one && one.state !== "closed") one.close();
      this.encoders = [0, 1].map((at) => this.made(at));
      this.width = this.configOf(0).width;
      this.whole = [true, true];
    }
    const at = Date.now();
    const room = Math.max(24_000, (this.rate / 8) * ((least + 120) / 1000));
    for (const which of [0, 1]) {
      const encoder = this.encoders[which];
      // A frame the line has no room for is left out before it is made, so
      // what follows still stands on what was sent.
      if (!encoder || encoder.state !== "configured" || encoder.encodeQueueSize > 2 || under > room * (which === 0 ? 1 : 1.5)) continue;
      const copy = new VideoFrame(frame, { timestamp: at * 1000 });
      encoder.encode(copy, { keyFrame: this.whole[which] });
      this.whole[which] = false;
      copy.close();
    }
  }

  private made(which: number): VideoEncoder {
    const encoder = new VideoEncoder({
      output: (chunk) => this.lines.show(this.kind + which, chunk.type === "key", this.codec, chunk.timestamp / 1000, chunk),
      error: () => undefined,
    });
    encoder.configure(this.configOf(which));
    return encoder;
  }

  stop() {
    clearInterval(this.tick);
    this.stopFrames();
    for (const one of this.encoders) if (one && one.state !== "closed") one.close();
  }
}

/** Draws one person's picture of a kind wherever it is shown. */
export class Seer {
  private decoder?: VideoDecoder;
  private kind = -1;
  private codec = -1;
  readonly places = new Set<HTMLCanvasElement>();

  take(frame: Frame) {
    if (frame.kind !== this.kind || frame.codec !== this.codec || this.decoder?.state !== "configured") {
      // Another size, or the first: it begins with a whole picture.
      if (!frame.whole || frame.codec >= CODECS.length) return;
      this.kind = frame.kind;
      if (frame.codec !== this.codec || this.decoder?.state !== "configured") {
        if (this.decoder && this.decoder.state !== "closed") this.decoder.close();
        this.codec = frame.codec;
        this.decoder = new VideoDecoder({ output: (made) => this.draw(made), error: () => undefined });
        this.decoder.configure({ codec: CODECS[frame.codec]!, optimizeForLatency: true });
      }
    }
    this.decoder!.decode(new EncodedVideoChunk({ type: frame.whole ? "key" : "delta", timestamp: frame.at * 1000, data: frame.data }));
  }

  private draw(frame: VideoFrame) {
    for (const place of this.places) {
      if (place.width !== frame.displayWidth || place.height !== frame.displayHeight) {
        place.width = frame.displayWidth;
        place.height = frame.displayHeight;
      }
      place.getContext("2d")?.drawImage(frame, 0, 0);
    }
    frame.close();
  }

  close() {
    if (this.decoder && this.decoder.state !== "closed") this.decoder.close();
  }
}
