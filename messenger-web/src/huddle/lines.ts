// A huddle's two lines to the server — voices on one, pictures on the other
// — and the frames they carry (internal/messenger/huddle says what each is).
// A line cut is opened again with a new ticket.

export const VOICE = 1;
export const CAMERA = 2;
export const SCREEN = 4;
export const SCREEN_SOUND = 6;
const ANSWER = 8;
const ASK = 9;
const PEOPLE = 10;
const WANTS = 11;
const STATE = 12;
const REACTION = 13;
const FALL = 14;
const HEAD = 12;

export type HuddleState = { muted: boolean; video?: boolean; screen?: boolean; sticker?: string };
export type HuddlePerson = { n: number; id: string; state: HuddleState };
/** colour is how a picture's colours are written (pictures.ts), beside its codec. */
export type Frame = { kind: number; whole: boolean; from: number; codec: number; colour: number; at: number; data: Uint8Array };

const packed = (kind: number, whole: boolean, codec: number, at: number, data: { byteLength: number; copyTo?: (to: Uint8Array) => void } | Uint8Array) => {
  const bytes = new Uint8Array(HEAD + data.byteLength);
  bytes[0] = kind;
  bytes[1] = whole ? 1 : 0;
  bytes[3] = codec;
  new DataView(bytes.buffer).setBigUint64(4, BigInt(Math.round(at)));
  if (data instanceof Uint8Array) bytes.set(data, HEAD);
  else data.copyTo?.(bytes.subarray(HEAD));
  return bytes;
};
const words = (value: unknown) => new TextEncoder().encode(JSON.stringify(value));

export class Lines {
  private voice?: WebSocket;
  private picture?: WebSocket;
  private over = false;
  private tries = 0;
  // What is under way on the pictures' line: how much was sent and has been
  // answered for, how long an answer takes and the least it took.
  private sent = 0;
  private answered = 0;
  private flight = new Map<number, number>();
  private trip = 100;
  private least = 1e9;
  private state: HuddleState = { muted: true };
  private wants: Record<string, number> = {};

  constructor(
    private on: {
      frame: (frame: Frame) => void;
      people: (people: HuddlePerson[]) => void;
      reaction: (from: number, name: string) => void;
      // A whole picture of a kind is wanted of this person.
      ask: (kind: number) => void;
      // LiveKit doesn't reach someone here: these lines carry the huddle.
      fall: () => void;
      // The lines are up, or cut.
      up: (up: boolean) => void;
      // A ticket for lines anew; null when the server doesn't answer, and when
      // the huddle is over or they may not, which closes these lines.
      ticket: () => Promise<string | null>;
    },
  ) {}

  async open(ticket: string): Promise<void> {
    const address = (part: string) => `${window.location.origin.replace(/^http/, "ws")}/messenger/huddle?ticket=${encodeURIComponent(ticket)}&part=${part}`;
    const line = (part: string) => {
      const socket = new WebSocket(address(part));
      socket.binaryType = "arraybuffer";
      socket.onmessage = ({ data }) => this.take(new Uint8Array(data as ArrayBuffer));
      socket.onclose = () => this.cut(socket);
      return socket;
    };
    this.sent = this.answered = 0;
    this.flight.clear();
    this.voice = line("voice");
    this.picture = line("picture");
    this.voice.onopen = () => {
      this.tries = 0;
      this.on.up(true);
      this.stand(this.state);
    };
    this.picture.onopen = () => this.want(this.wants);
  }

  private cut(socket: WebSocket) {
    if (this.over || (socket !== this.voice && socket !== this.picture)) return;
    const others = [this.voice, this.picture];
    this.voice = this.picture = undefined;
    for (const one of others) one?.close();
    this.on.up(false);
    this.again();
  }

  // Opens them anew, asking till the server answers: it may be starting again
  // itself.
  private again() {
    setTimeout(async () => {
      if (this.over) return;
      const ticket = await this.on.ticket();
      if (this.over) return;
      if (ticket) void this.open(ticket);
      else this.again();
    }, Math.min(8000, 300 * 2 ** this.tries++));
  }

  private take(bytes: Uint8Array) {
    if (bytes.length < HEAD) return;
    const time = Number(new DataView(bytes.buffer, bytes.byteOffset).getBigUint64(4));
    const body = () => new TextDecoder().decode(bytes.subarray(HEAD));
    switch (bytes[0]) {
      case ANSWER:
        this.answered = time;
        for (const [upTo, when] of this.flight) {
          if (upTo > time) break;
          this.flight.delete(upTo);
          const took = performance.now() - when;
          this.trip = this.trip * 0.8 + took * 0.2;
          this.least = Math.min(this.least * 1.0005, took);
        }
        return;
      case ASK:
        return this.on.ask(bytes[1]!);
      case PEOPLE:
        return this.on.people(JSON.parse(body()) as HuddlePerson[]);
      case FALL:
        return this.on.fall();
      case REACTION:
        return this.on.reaction(bytes[2]!, body());
      default:
        this.on.frame({ kind: bytes[0]!, whole: bytes[1] === 1, from: bytes[2]!, codec: bytes[3]! & 15, colour: bytes[3]! >> 4, at: time, data: bytes.subarray(HEAD) });
    }
  }

  private say(kind: number, body: Uint8Array) {
    if (this.voice?.readyState === WebSocket.OPEN) this.voice.send(packed(kind, true, 0, 0, body));
  }

  /** How this person stands, said to everyone. */
  stand(state: HuddleState) {
    this.state = state;
    this.say(STATE, words(state));
  }

  /** LiveKit doesn't reach this person. */
  fall() {
    this.say(FALL, new Uint8Array());
  }

  react(name: string) {
    this.say(REACTION, new TextEncoder().encode(name));
  }

  /** Which size of which picture this screen has a place for. */
  want(wants: Record<string, number>) {
    this.wants = wants;
    if (this.picture?.readyState === WebSocket.OPEN) this.picture.send(packed(WANTS, true, 0, 0, words(wants)));
  }

  sound(kind: number, at: number, chunk: EncodedAudioChunk) {
    // A voice that would come far too late is let go.
    if (this.voice?.readyState === WebSocket.OPEN && this.voice.bufferedAmount < 32_000) this.voice.send(packed(kind, true, 0, at, chunk));
  }

  show(kind: number, whole: boolean, codec: number, colour: number, at: number, chunk: EncodedVideoChunk) {
    if (this.picture?.readyState !== WebSocket.OPEN) return;
    const bytes = packed(kind, whole, codec | (colour << 4), at, chunk);
    this.sent += bytes.length;
    this.flight.set(this.sent, performance.now());
    this.picture.send(bytes);
  }

  /** How the pictures' line stands: bytes under way, and by how much an
   * answer takes longer than it once did (what waits along the way). */
  get flow() {
    return { open: this.picture?.readyState === WebSocket.OPEN, under: this.sent - this.answered, queued: this.flight.size ? Math.max(0, this.trip - this.least) : 0, least: Math.min(this.least, 1000) };
  }

  close() {
    this.over = true;
    this.voice?.close();
    this.picture?.close();
  }
}
