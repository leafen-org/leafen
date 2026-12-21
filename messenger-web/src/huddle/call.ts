// The huddle this person is in: its lines, their microphone, camera and
// shared screen, and everyone's sound and pictures by the way they go, as one
// thing the screen follows.
import { callMethod } from "../api";
import { keep, kept } from "../kept";
import { cameraWith, huddleBackdrop } from "./background";
import { CAMERA, Lines, SCREEN, SCREEN_SOUND, VOICE, type HuddlePerson, type HuddleState } from "./lines";
import { OwnLines } from "./ownLines";
import { canShow } from "./pictures";
import { Relayed, type Place } from "./relayed";
import type { Way } from "./way";
import { prefNow } from "../myPrefs";
import { ringIn } from "../ringSounds";

export type Room = {
  id: string;
  name: string;
  created_by: string;
  date_start: number;
  date_end: number;
  participants: string[];
  participant_history: string[];
  has_ended: boolean;
  channels: string[];
  thread_root_ts: string;
  // The picture behind its people, as one of them chose ("" the plain one).
  theme?: string;
};

export type Picks = { mic?: string; speaker?: string; camera?: string };
/** The devices last picked on this computer. */
export const picks = (): Picks => ({ mic: kept("huddle_mic") || undefined, speaker: kept("huddle_speaker") || undefined, camera: kept("huddle_camera") || undefined });

const exactly = (id?: string) => (id ? { deviceId: { ideal: id } } : {});

// Its gain and noise kept as the reader chose (환경설정 › 오디오 및 비디오, each on as it comes).
export const takeMic = (mic?: string) =>
  navigator.mediaDevices.getUserMedia({
    audio: { ...exactly(mic), echoCancellation: true, noiseSuppression: prefNow("huddle_noise") !== "false", autoGainControl: prefNow("huddle_auto_gain") !== "false" },
  });
// Its background blurred where the reader asked (환경설정 › 오디오 및 비디오).
export const takeCamera = (camera?: string) => cameraWith({ ...exactly(camera), width: { ideal: 1280 }, height: { ideal: 720 }, frameRate: { ideal: 30 } }, huddleBackdrop());

/** Says a person is out of a huddle; where that isn't heard or is refused,
 * the server counts them out once their lines are cut. */
const out = async (room: string): Promise<boolean> => (await callMethod("huddles.leave", { room })).ok;

export class Call {
  people: HuddlePerson[] = [];
  state: HuddleState = { muted: true };
  up = false;
  /** Who is speaking now, by their number; 0 is this person. */
  speaking = new Set<number>();
  /** The emoji over people for a moment: who, which. */
  reactions: { key: number; from: number; name: string }[] = [];
  /** Why the microphone, the camera or the screen couldn't be taken. */
  why = "";
  /** This person's own camera, as they see it. */
  camera: MediaStream | null = null;
  private mic: MediaStream | null = null;
  private screen: MediaStream | null = null;
  private lines: Lines;
  private way: Way;
  // Those shown, so another way shows them in the same places.
  private shown = new Set<{ from: number; kind: number; place: HTMLElement; off?: () => void }>();
  private heard = new Map<number, number>();
  private told = new Set<() => void>();
  private version = 0;
  private beat: ReturnType<typeof setInterval>;
  private reacted = 0;
  private over = false;
  private pops: AudioContext | null = null;

  constructor(
    readonly me: string,
    readonly channel: string,
    public room: Room,
    ticket: string,
    place: Place | undefined,
    private ended: () => void,
  ) {
    this.lines = new Lines({
      frame: (frame) => this.way instanceof OwnLines && this.way.take(frame),
      people: (people) => this.here(people),
      reaction: (from, name) => this.reactionOf(from, name),
      ask: (kind) => this.way instanceof OwnLines && this.way.ask(kind),
      fall: () => this.fall(),
      up: (up) => {
        this.up = up;
        // LiveKit was over before these lines opened (a browser without
        // WebRTC is refused at once): said now that it can be.
        if (up && this.gone) this.lost();
        this.say();
      },
      ticket: async () => {
        // Back to this huddle: over meanwhile, it is refused, and none begins.
        const answer = await callMethod("huddles.join", { channel: this.channel, room: this.room.id });
        if (!answer.ok) {
          if (answer.error !== "network" && !answer.error.startsWith("http_")) this.end();
          return null;
        }
        // Cut for so long that LiveKit let go of them too: a place anew.
        const place = answer.media as Place | undefined;
        if (!place) this.fall();
        else if (this.gone) this.go(this.relayed(place));
        return String(answer.ticket);
      },
    });
    this.way = place ? this.relayed(place) : new OwnLines(this.lines, this.heardAt);
    // Whoever hasn't been heard for a moment isn't speaking.
    this.beat = setInterval(() => {
      const now = performance.now();
      let changed = false;
      for (const from of this.speaking) if (now - (this.heard.get(from) ?? 0) > 400) (this.speaking.delete(from), (changed = true));
      if (changed) this.say();
    }, 200);
    void this.lines.open(ticket);
  }

  // How the screen follows.
  follow = (tell: () => void) => {
    this.told.add(tell);
    return () => this.told.delete(tell);
  };
  seen = () => this.version;
  private say() {
    this.version++;
    for (const one of this.told) one();
  }

  async wake() {
    await this.way.wake().catch(() => undefined);
    const { speaker } = picks();
    if (speaker) await this.way.through(speaker).catch(() => undefined);
  }

  /** Whether pictures go both ways here. */
  get shows() {
    return this.way instanceof Relayed || canShow();
  }

  // Set once LiveKit is gone while this person's lines are cut too: they get
  // a place anew with their next ticket, or go by the lines once those open.
  private gone = false;

  private relayed(place: Place): Way {
    this.gone = false;
    return new Relayed(place, this.heardAt, () => (this.up ? this.lost() : (this.gone = true)));
  }

  /** LiveKit doesn't reach this person: the huddle goes by its own lines. */
  private lost() {
    this.gone = false;
    this.lines.fall();
    this.fall();
  }

  /** The huddle goes by its own lines from now on. */
  private fall() {
    if (!(this.way instanceof OwnLines)) this.go(new OwnLines(this.lines, this.heardAt));
  }

  /** Takes another way, with everything that went by the one before. */
  private go(way: Way) {
    if (this.over) return way.close();
    for (const one of this.shown) one.off?.();
    this.way.close();
    this.way = way;
    way.keep(this.people);
    way.mute(this.state.muted);
    void this.wake();
    for (const [kind, stream] of [[VOICE, this.mic], [CAMERA, this.camera], [SCREEN, this.screen], [SCREEN_SOUND, this.screen]] as const) {
      const track = (kind === VOICE || kind === SCREEN_SOUND ? stream?.getAudioTracks() : stream?.getVideoTracks())?.[0];
      if (track) void way.send(kind, track).then(() => kind === VOICE && way.mute(this.state.muted));
    }
    for (const one of this.shown) this.put(one);
    this.say();
  }

  private stand(change: Partial<HuddleState>) {
    this.state = { ...this.state, ...change };
    this.lines.stand(this.state);
    this.say();
  }

  private heardAt = (from: number, level: number) => {
    if (level < 0.015) return;
    this.heard.set(from, performance.now());
    if (this.speaking.has(from)) return;
    this.speaking.add(from);
    this.say();
  };

  private here(people: HuddlePerson[]) {
    this.people = people;
    this.way.keep(people);
    this.say();
  }

  private put(one: { from: number; kind: number; place: HTMLElement; off?: () => void }) {
    const who = this.people.find((each) => each.n === one.from);
    one.off = who ? this.way.show(who, one.kind, one.place) : undefined;
  }

  /** Shows someone's picture in a place, as large as it is there; answers how
   * to take it out. */
  show(from: number, kind: typeof CAMERA | typeof SCREEN, place: HTMLElement): () => void {
    const one: { from: number; kind: number; place: HTMLElement; off?: () => void } = { from, kind, place };
    this.shown.add(one);
    this.put(one);
    return () => {
      this.shown.delete(one);
      one.off?.();
    };
  }

  private async tried(what: string, run: () => Promise<void>) {
    try {
      await run();
      this.why = "";
    } catch (error) {
      const name = (error as DOMException).name;
      this.why = `${what}_${name === "NotAllowedError" || name === "SecurityError" ? "refused" : name === "NotFoundError" ? "none" : "failed"}`;
    }
    this.say();
  }

  /** The microphone on or off; taken at the first time it is on. */
  async mute(muted: boolean) {
    if (!muted && !this.mic) {
      await this.tried("mic", async () => {
        const mic = await takeMic(picks().mic);
        this.mic = mic;
        const track = mic.getAudioTracks()[0] ?? null;
        if (track) track.onended = () => this.mic === mic && void this.micGone();
        await this.way.send(VOICE, track);
      });
      if (!this.mic) return;
    }
    for (const track of this.mic?.getAudioTracks() ?? []) track.enabled = !muted;
    this.way.mute(muted);
    this.stand({ muted });
  }

  // The microphone was pulled out, or taken back: another that is there goes
  // on in its place, and where none does the person is muted, so nobody
  // waits for words that don't come.
  private async micGone() {
    this.mic = null;
    if (!this.state.muted) await this.mute(false);
    if (this.mic) return;
    await this.way.send(VOICE, null);
    this.way.mute(true);
    this.stand({ muted: true });
  }

  async video(on: boolean) {
    if (this.camera) void this.way.send(CAMERA, null);
    for (const track of this.camera?.getTracks() ?? []) track.stop();
    this.camera = null;
    if (on)
      await this.tried("camera", async () => {
        this.camera = await takeCamera(picks().camera);
        const track = this.camera.getVideoTracks()[0]!;
        track.onended = () => void this.video(false);
        void this.way.send(CAMERA, track);
      });
    this.stand({ video: Boolean(this.camera) });
  }

  async share(on: boolean) {
    if (this.screen) for (const kind of [SCREEN, SCREEN_SOUND]) void this.way.send(kind, null);
    for (const track of this.screen?.getTracks() ?? []) track.stop();
    this.screen = null;
    if (on)
      await this.tried("screen", async () => {
        this.screen = await navigator.mediaDevices.getDisplayMedia({ video: { frameRate: { max: 15 } }, audio: true });
        const track = this.screen.getVideoTracks()[0]!;
        track.contentHint = "detail";
        track.onended = () => void this.share(false);
        void this.way.send(SCREEN, track);
        const sound = this.screen.getAudioTracks()[0];
        if (sound) void this.way.send(SCREEN_SOUND, sound);
      });
    // Closing the browser's own window of screens is a change of mind.
    if (this.why === "screen_refused") this.why = "";
    this.stand({ screen: Boolean(this.screen) });
  }

  /** Another microphone, speaker or camera, from here on. */
  async pick(which: keyof Picks, id: string) {
    keep(`huddle_${which}`, id);
    if (which === "speaker") await this.way.through(id).catch(() => undefined);
    else if (which === "camera") this.camera && (await this.video(true));
    else if (this.mic) {
      for (const track of this.mic.getTracks()) track.stop();
      this.mic = null;
      await this.mute(this.state.muted);
      if (this.state.muted) await this.mute(true);
    }
  }

  sticker(sticker: string) {
    this.stand({ sticker });
  }

  react(name: string) {
    this.lines.react(name);
    this.reactionOf(0, name);
  }

  private reactionOf(from: number, name: string) {
    // A sound as an emoji is sent or comes, where the reader lets it (환경설정 › 접근성).
    if (prefNow("reader_huddle_sounds") !== "false" && prefNow("mute_huddles") !== "true") ringIn((this.pops ??= new AudioContext()), "pop");
    const key = ++this.reacted;
    this.reactions = [...this.reactions, { key, from, name }];
    this.say();
    setTimeout(() => {
      this.reactions = this.reactions.filter((one) => one.key !== key);
      this.say();
    }, 4000);
  }

  /** Out of the huddle, by this person's own word or the server's. */
  end() {
    if (this.over) return;
    this.over = true;
    clearInterval(this.beat);
    void this.pops?.close();
    for (const stream of [this.mic, this.camera, this.screen]) for (const track of stream?.getTracks() ?? []) track.stop();
    this.way.close();
    this.lines.close();
    this.ended();
  }

  leave() {
    void out(this.room.id);
    this.end();
  }
}
