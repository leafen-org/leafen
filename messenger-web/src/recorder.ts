// Recording a clip in the browser: sound alone, or a picture drawn from the
// camera, a shared screen (the camera small in its corner) or, with neither,
// the reader's photo on a quiet ground — all onto one canvas, so any of them
// turns on or off while it records. The sound's loudness is measured on the
// way for the shape its player draws.

/** The longest a clip lasts, as Slack's. */
export const CLIP_MOST = 5 * 60 * 1000;
const WIDTH = 1280;
const HEIGHT = 720;
const FRAMES = 30;

// The first kinds play everywhere; the rest where the browser records no
// other.
const VIDEO_KINDS = ["video/mp4;codecs=avc1.42E01E,mp4a.40.2", "video/mp4", "video/webm;codecs=vp9,opus", "video/webm;codecs=vp8,opus", "video/webm"];
const AUDIO_KINDS = ["audio/mp4;codecs=mp4a.40.2", "audio/mp4", "audio/webm;codecs=opus", "audio/webm", "audio/ogg;codecs=opus"];

function kindOf(kinds: string[]): string {
  return kinds.find((kind) => MediaRecorder.isTypeSupported(kind)) ?? "";
}

export type Recorded = { file: File; duration: number; samples: number[] };

/** Loudness along a sound, 0 to 100, in at most so many samples. */
export function shapeOf(levels: number[], count = 100): number[] {
  if (levels.length === 0) return [];
  const most = Math.max(...levels, 0.02);
  const size = Math.max(1, levels.length / count);
  return Array.from({ length: Math.min(count, levels.length) }, (_, i) => {
    const part = levels.slice(Math.floor(i * size), Math.max(Math.floor(i * size) + 1, Math.floor((i + 1) * size)));
    return Math.round((Math.max(...part) / most) * 100);
  });
}

// A clock that goes on at its pace while the page is out of sight (another
// window being shared), where the page's own timers slow down.
function steady(every: number, run: () => void): () => void {
  const worker = new Worker(new URL("./ticker.worker.ts", import.meta.url), { type: "module" });
  worker.onmessage = run;
  worker.postMessage(every);
  return () => worker.terminate();
}

/** One recording: its sound's source, its loudness, and the file it makes. */
export class Recording {
  private recorder: MediaRecorder;
  private parts: Blob[] = [];
  private levels: number[] = [];
  private measured: () => void;
  private started = 0;
  private before = 0;
  private context = new AudioContext();
  private analyser = this.context.createAnalyser();
  private kind: string;

  constructor(
    stream: MediaStream,
    private video: boolean,
  ) {
    this.kind = kindOf(video ? VIDEO_KINDS : AUDIO_KINDS);
    this.recorder = new MediaRecorder(stream, this.kind ? { mimeType: this.kind, ...(video ? { videoBitsPerSecond: 2_500_000 } : {}) } : undefined);
    this.recorder.ondataavailable = (event) => event.data.size > 0 && this.parts.push(event.data);
    if (stream.getAudioTracks().length > 0) this.context.createMediaStreamSource(new MediaStream(stream.getAudioTracks())).connect(this.analyser);
    const wave = new Float32Array(this.analyser.fftSize);
    this.measured = steady(100, () => {
      if (this.recorder.state !== "recording") return;
      this.analyser.getFloatTimeDomainData(wave);
      this.levels.push(Math.max(...wave.map(Math.abs)));
    });
  }

  start() {
    this.started = performance.now();
    this.recorder.start(1000);
  }
  pause() {
    this.before = this.time;
    this.recorder.pause();
  }
  resume() {
    this.started = performance.now();
    this.recorder.resume();
  }
  get paused() {
    return this.recorder.state === "paused";
  }
  /** How long it has recorded, in milliseconds. */
  get time() {
    return this.before + (this.recorder.state === "recording" ? performance.now() - this.started : 0);
  }
  /** The last loudnesses, for the bars that move while it records. */
  latest(count: number) {
    return this.levels.slice(-count);
  }

  /** Ends it, answering the file. */
  stop(name: string): Promise<Recorded> {
    const duration = Math.min(Math.round(this.time), CLIP_MOST);
    return new Promise((resolve) => {
      this.recorder.onstop = () => {
        const kind = (this.recorder.mimeType || this.kind || (this.video ? "video/webm" : "audio/webm")).split(";")[0];
        const ending = kind.endsWith("/mp4") ? (this.video ? "mp4" : "m4a") : kind.endsWith("/ogg") ? "ogg" : "webm";
        resolve({ file: new File(this.parts, `${name}.${ending}`, { type: kind }), duration, samples: shapeOf(this.levels) });
        this.drop();
      };
      this.recorder.stop();
    });
  }

  /** Lets go of the measuring; the stream's tracks are its maker's. */
  drop() {
    this.measured();
    if (this.recorder.state !== "inactive") {
      this.recorder.onstop = null;
      this.recorder.stop();
    }
    if (this.context.state !== "closed") void this.context.close();
  }
}

function playing(stream: MediaStream): HTMLVideoElement {
  const video = document.createElement("video");
  video.srcObject = stream;
  video.muted = true;
  video.playsInline = true;
  void video.play().catch(() => undefined);
  return video;
}

/** The picture of a video clip: what it draws changes as its parts come and go. */
export class Stage {
  readonly canvas = document.createElement("canvas");
  private camera: HTMLVideoElement | null = null;
  private screen: HTMLVideoElement | null = null;
  private photo: HTMLImageElement | null = null;
  private stopDrawing: () => void;

  constructor(private colors: { ground: string; text: string }, private letters: string) {
    this.canvas.width = WIDTH;
    this.canvas.height = HEIGHT;
    this.draw();
    this.stopDrawing = steady(1000 / FRAMES, () => this.draw());
  }
  setCamera(stream: MediaStream | null) {
    this.camera = stream ? playing(stream) : null;
  }
  setScreen(stream: MediaStream | null) {
    this.screen = stream ? playing(stream) : null;
  }
  setPhoto(url: string | undefined) {
    if (!url) return;
    const photo = new Image();
    photo.onload = () => (this.photo = photo);
    photo.src = url;
  }
  stream(): MediaStream {
    return this.canvas.captureStream(FRAMES);
  }
  drop() {
    this.stopDrawing();
  }

  // A picture fitted into a box, whole (a screen) or filling it (a camera).
  private fit(from: HTMLVideoElement, x: number, y: number, width: number, height: number, whole: boolean) {
    const g = this.canvas.getContext("2d");
    if (!g || !from.videoWidth) return;
    const scale = (whole ? Math.min : Math.max)(width / from.videoWidth, height / from.videoHeight);
    const w = from.videoWidth * scale;
    const h = from.videoHeight * scale;
    g.save();
    g.beginPath();
    g.roundRect(x, y, width, height, whole ? 0 : width < WIDTH ? 24 : 0);
    g.clip();
    g.drawImage(from, x + (width - w) / 2, y + (height - h) / 2, w, h);
    g.restore();
  }
  private draw() {
    const g = this.canvas.getContext("2d");
    if (!g) return;
    g.fillStyle = this.colors.ground;
    g.fillRect(0, 0, WIDTH, HEIGHT);
    if (this.screen) {
      this.fit(this.screen, 0, 0, WIDTH, HEIGHT, true);
      if (this.camera) this.fit(this.camera, WIDTH - 300, HEIGHT - 210, 276, 186, false);
    } else if (this.camera) this.fit(this.camera, 0, 0, WIDTH, HEIGHT, false);
    else {
      const side = 280;
      const x = (WIDTH - side) / 2;
      const y = (HEIGHT - side) / 2;
      g.save();
      g.beginPath();
      g.roundRect(x, y, side, side, 32);
      g.clip();
      if (this.photo) g.drawImage(this.photo, x, y, side, side);
      else {
        g.fillStyle = this.colors.text;
        g.font = `700 ${side * 0.4}px sans-serif`;
        g.textAlign = "center";
        g.textBaseline = "middle";
        g.fillText(this.letters, WIDTH / 2, HEIGHT / 2);
      }
      g.restore();
    }
  }
}

/** A still of a clip at a moment, as a JPEG. */
export async function stillOf(video: HTMLVideoElement, at: number): Promise<Blob | null> {
  if (Math.abs(video.currentTime - at) > 0.01) {
    video.currentTime = at;
    await new Promise((done) => video.addEventListener("seeked", done, { once: true }));
  }
  const canvas = document.createElement("canvas");
  canvas.width = 640;
  canvas.height = Math.round((640 * (video.videoHeight || 9)) / (video.videoWidth || 16));
  canvas.getContext("2d")?.drawImage(video, 0, 0, canvas.width, canvas.height);
  return new Promise((resolve) => canvas.toBlob(resolve, "image/jpeg", 0.85));
}

/** "0:04", "1:02:03". */
export function clockOf(milliseconds: number): string {
  const total = Math.max(0, Math.floor(milliseconds / 1000));
  const pad = (n: number) => String(n).padStart(2, "0");
  const hours = Math.floor(total / 3600);
  const minutes = Math.floor((total % 3600) / 60);
  return hours ? `${hours}:${pad(minutes)}:${pad(total % 60)}` : `${minutes}:${pad(total % 60)}`;
}
