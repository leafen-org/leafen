// What stands behind a person on their camera, in a huddle and in a clip, as
// Slack's: the room as it is, blurred (환경설정 › 오디오 및 비디오, a clip's
// ✧), or a picture of their own (a clip's ✧ › 배경 이미지 업로드). The
// browser's own blur where it has one; elsewhere, and for a picture, the
// person is found in each frame and the rest blurred or replaced
// (backgroundLayer.ts — MediaPipe's selfie segmenter, carried with the
// messenger and fetched the first time a background is asked for).
import { prefNow } from "../myPrefs";

/** None, the room blurred, or a picture (its address on this page). */
export type Backdrop = "" | "blur" | { image: string };

/** A huddle's: blurred as the preference says. */
export const huddleBackdrop = (): Backdrop => (prefNow("huddle_blur") === "true" ? "blur" : "");

/** The camera's picture with its background as asked: the camera as it is
 * where none is, or where the person can't be found here. */
export async function cameraWith(video: MediaTrackConstraints, backdrop: Backdrop): Promise<MediaStream> {
  const stream = await navigator.mediaDevices.getUserMedia({ video: { ...video, ...(backdrop === "blur" ? { backgroundBlur: true } : {}) } as MediaTrackConstraints });
  const track = stream.getVideoTracks()[0];
  if (!backdrop || !track || (backdrop === "blur" && (track.getSettings() as { backgroundBlur?: boolean }).backgroundBlur)) return stream;
  try {
    const { layered } = await import("./backgroundLayer");
    return await layered(stream, backdrop);
  } catch (error) {
    console.warn("messenger: the camera's background couldn't be changed", error);
    return stream;
  }
}
