// LiveKit as the huddle's way: its room at the messenger's own address, the
// media straight to the server where nothing stands between, or through the
// door its pages come by (internal/messenger/huddle/media).
import { DisconnectReason, Room, RoomEvent, Track, type RemoteTrack, type TrackPublishOptions } from "livekit-client";

import { CAMERA, SCREEN, SCREEN_SOUND, VOICE, type HuddlePerson } from "./lines";
import type { Loud, Way } from "./way";

/** A person's place in the huddle's room, as the server gives it. */
export type Place = { token: string; ways: RTCIceServer[] };

const SOURCES: Record<number, Track.Source> = { [VOICE]: Track.Source.Microphone, [CAMERA]: Track.Source.Camera, [SCREEN]: Track.Source.ScreenShare, [SCREEN_SOUND]: Track.Source.ScreenShareAudio };
const SENT: Record<number, TrackPublishOptions> = {
  [VOICE]: { dtx: true, red: true },
  [CAMERA]: { simulcast: true, videoEncoding: { maxBitrate: 1_500_000, maxFramerate: 30 } },
  [SCREEN]: { simulcast: true, screenShareEncoding: { maxBitrate: 3_000_000, maxFramerate: 15 } },
  [SCREEN_SOUND]: { dtx: false, red: false, audioPreset: { maxBitrate: 96_000 } },
};

// How long LiveKit may take to open before the huddle goes by its own lines.
const WAIT = 8000;

export class Relayed implements Way {
  private room = new Room({ adaptiveStream: true, dynacast: true, disconnectOnPageLeave: false, stopLocalTrackOnUnpublish: false });
  private numbers = new Map<string, number>();
  private sent = new Map<number, MediaStreamTrack>();
  // Where each person's pictures are shown, by their ID and the kind.
  private places = new Map<string, Set<HTMLVideoElement>>();
  private heard = document.createElement("div");
  private beat: ReturnType<typeof setInterval>;
  private opened: Promise<void>;
  private over = false;

  constructor(
    place: Place,
    private loud: Loud,
    // LiveKit doesn't open, or is gone for good: why.
    private lost: () => void,
  ) {
    this.heard.hidden = true;
    document.body.append(this.heard);
    this.room.on(RoomEvent.TrackSubscribed, (track, publication, who) => this.came(track, publication.source, who.identity));
    this.room.on(RoomEvent.TrackUnsubscribed, (track) => {
      for (const element of track.detach()) if (track.kind === Track.Kind.Audio) element.remove();
    });
    this.room.on(RoomEvent.Disconnected, (reason) => {
      // Joined from somewhere else, or the huddle goes by its lines: the
      // call hears of both itself.
      if (!this.over && reason !== DisconnectReason.DUPLICATE_IDENTITY && reason !== DisconnectReason.ROOM_DELETED && reason !== DisconnectReason.PARTICIPANT_REMOVED) this.lost();
    });
    this.beat = setInterval(() => {
      for (const one of [this.room.localParticipant, ...this.room.remoteParticipants.values()]) {
        const from = one === this.room.localParticipant ? 0 : this.numbers.get(one.identity);
        if (one.isSpeaking && from !== undefined) this.loud(from, 1);
      }
    }, 200);
    const address = `${window.location.origin.replace(/^http/, "ws")}/messenger/huddle/media`;
    this.opened = this.room.connect(address, place.token, { rtcConfig: { iceServers: place.ways }, peerConnectionTimeout: WAIT, websocketTimeout: WAIT, maxRetries: 0 });
    this.opened.catch(() => this.over || this.lost());
  }

  private came(track: RemoteTrack, source: Track.Source, who: string) {
    if (track.kind === Track.Kind.Audio) return void this.heard.append(track.attach());
    const kind = source === Track.Source.ScreenShare ? SCREEN : CAMERA;
    for (const video of this.places.get(`${who}:${kind}`) ?? []) track.attach(video);
  }

  async send(kind: number, track: MediaStreamTrack | null) {
    const before = this.sent.get(kind);
    if (track) this.sent.set(kind, track);
    else this.sent.delete(kind);
    await this.opened.catch(() => undefined);
    // Another came meanwhile, or the way is over.
    if (this.over || this.sent.get(kind) !== (track ?? undefined)) return;
    const { localParticipant } = this.room;
    if (before) await localParticipant.unpublishTrack(before, false).catch(() => undefined);
    if (track) await localParticipant.publishTrack(track, { source: SOURCES[kind], ...SENT[kind] }).catch(() => undefined);
  }

  mute(muted: boolean) {
    void this.opened.then(
      async () => {
        const mine = this.room.localParticipant.getTrackPublication(Track.Source.Microphone);
        await (muted ? mine?.mute() : mine?.unmute());
      },
      () => undefined,
    );
  }

  show(who: HuddlePerson, kind: number, place: HTMLElement) {
    const key = `${who.id}:${kind}`;
    const video = document.createElement("video");
    video.autoplay = video.muted = video.playsInline = true;
    place.append(video);
    const here = this.places.get(key) ?? new Set();
    this.places.set(key, here.add(video));
    const track = () => this.room.remoteParticipants.get(who.id)?.getTrackPublication(SOURCES[kind]!)?.track;
    track()?.attach(video);
    return () => {
      track()?.detach(video);
      video.remove();
      here.delete(video);
    };
  }

  keep(people: HuddlePerson[]) {
    this.numbers = new Map(people.map((one) => [one.id, one.n]));
  }

  async through(speaker: string) {
    await this.room.switchActiveDevice("audiooutput", speaker);
  }

  async wake() {
    await this.room.startAudio();
  }

  close() {
    this.over = true;
    clearInterval(this.beat);
    void this.room.disconnect(false);
    this.heard.remove();
    for (const here of this.places.values()) for (const video of here) video.remove();
  }
}
