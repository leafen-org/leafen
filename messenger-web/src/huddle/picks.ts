// A huddle as its calls answer it, and the devices last picked for one on
// this computer: apart from the huddle itself (call.ts), which comes with all
// it takes as one is joined.
import { kept } from "../kept";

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
