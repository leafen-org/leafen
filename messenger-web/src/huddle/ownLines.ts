// The huddle's own lines as its way: every sound and picture made into
// frames here and handed on by the server.
import { CAMERA, SCREEN, SCREEN_SOUND, VOICE, type Frame, type HuddlePerson, type Lines } from "./lines";
import { canShow, Seer, Shower } from "./pictures";
import { canHear, Sounds } from "./sounds";
import type { Loud, Way } from "./way";

export class OwnLines implements Way {
  // None in a browser that has nothing to make sound of its pieces with: the huddle is followed without it, and the call says why.
  private sounds: Sounds | null;
  private showers = new Map<number, Shower>();
  private seers = new Map<string, Seer>();
  private wide = new Map<string, number>();
  private people: HuddlePerson[] = [];
  private wants = "";

  constructor(
    private lines: Lines,
    loud: Loud,
  ) {
    this.sounds = canHear() ? new Sounds(lines, loud) : null;
  }

  take(frame: Frame) {
    if (frame.kind === VOICE || frame.kind === SCREEN_SOUND) return this.sounds?.hear(frame);
    if (canShow()) this.seer(`${frame.from}:${frame.kind & ~1}`).take(frame);
  }

  /** A whole picture of a kind is wanted. */
  ask(kind: number) {
    this.showers.get(kind & ~1)?.ask(kind);
  }

  async send(kind: number, track: MediaStreamTrack | null) {
    if (kind === VOICE || kind === SCREEN_SOUND) return this.sounds?.send(kind, track);
    this.showers.get(kind)?.stop();
    this.showers.delete(kind);
    if (track && canShow()) this.showers.set(kind, new Shower(this.lines, kind as typeof CAMERA | typeof SCREEN, track));
  }

  mute(muted: boolean) {
    if (this.sounds) this.sounds.muted = muted;
  }

  private seer(key: string): Seer {
    let one = this.seers.get(key);
    if (!one) this.seers.set(key, (one = new Seer()));
    return one;
  }

  show(who: HuddlePerson, kind: number, place: HTMLElement) {
    const key = `${who.n}:${kind}`;
    const seer = this.seer(key);
    const canvas = document.createElement("canvas");
    place.append(canvas);
    seer.places.add(canvas);
    const look = () => {
      this.wide.set(key, place.clientWidth * window.devicePixelRatio);
      this.sayWants();
    };
    const sized = new ResizeObserver(look);
    sized.observe(place);
    return () => {
      sized.disconnect();
      canvas.remove();
      seer.places.delete(canvas);
      if (seer.places.size === 0) this.wide.delete(key);
      this.sayWants();
    };
  }

  private sayWants() {
    const wants: Record<string, number> = {};
    for (const one of this.people) {
      for (const kind of [CAMERA, SCREEN]) {
        const wide = this.wide.get(`${one.n}:${kind}`) ?? 0;
        wants[`${one.n}:${kind}`] = wide === 0 ? 0 : wide <= (kind === SCREEN ? 700 : 420) ? 1 : 2;
      }
    }
    const said = JSON.stringify(wants);
    if (said === this.wants) return;
    this.wants = said;
    this.lines.want(wants);
  }

  keep(people: HuddlePerson[]) {
    this.people = people;
    const numbers = new Set(people.map((one) => one.n));
    this.sounds?.keep(numbers);
    for (const [key, seer] of this.seers) {
      if (numbers.has(Number(key.split(":")[0]))) continue;
      seer.close();
      this.seers.delete(key);
    }
  }

  async through(speaker: string) {
    await this.sounds?.through(speaker);
  }

  async wake() {
    await this.sounds?.wake();
  }

  close() {
    for (const one of this.showers.values()) one.stop();
    for (const one of this.seers.values()) one.close();
    this.sounds?.close();
  }
}
