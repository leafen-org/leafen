// A camera's picture with the person kept and what is behind them blurred or
// replaced by a picture: each frame, MediaPipe's selfie segmenter (Apache
// 2.0, its runtime and model carried with the messenger, never fetched from
// elsewhere) says how sure it is each spot is the person; the frame is drawn
// over the background through that, its edges soft as the model's are.
import { ImageSegmenter, type MPMask } from "@mediapipe/tasks-vision";
import loader from "@mediapipe/tasks-vision/wasm/vision_wasm_internal.js?url&no-inline";
import runtime from "@mediapipe/tasks-vision/wasm/vision_wasm_internal.wasm?url&no-inline";

import model from "./selfie_segmenter.tflite?url&no-inline";

let made: Promise<ImageSegmenter> | null = null;
// On the graphics card where it can be, on the processor where it can't.
const segmenter = () =>
  (made ??= (async () => {
    const fileset = { wasmLoaderPath: loader, wasmBinaryPath: runtime };
    const options = (delegate: "GPU" | "CPU") => ({ baseOptions: { modelAssetPath: model, delegate }, runningMode: "VIDEO" as const, outputConfidenceMasks: true, outputCategoryMask: false });
    try {
      return await ImageSegmenter.createFromOptions(fileset, options("GPU"));
    } catch {
      return await ImageSegmenter.createFromOptions(fileset, options("CPU"));
    }
  })().catch((error) => {
    made = null;
    throw error;
  }));

// One clock for every picture the segmenter is given, which must only go on.
let clock = 0;
const tick = () => (clock = Math.max(clock + 1, performance.now()));

const picture = (address: string) =>
  new Promise<HTMLImageElement>((resolve, reject) => {
    const image = new Image();
    image.onload = () => resolve(image);
    image.onerror = reject;
    image.src = address;
  });

const canvas = (width: number, height: number) => Object.assign(document.createElement("canvas"), { width, height });

/** The camera's stream, its background changed; stopping its picture stops the camera. */
export async function layered(camera: MediaStream, backdrop: "blur" | { image: string }): Promise<MediaStream> {
  const [found, behind] = await Promise.all([segmenter(), backdrop === "blur" ? null : picture(backdrop.image)]);
  const source = camera.getVideoTracks()[0]!;
  const video = document.createElement("video");
  video.muted = true;
  video.playsInline = true;
  video.srcObject = camera;
  await video.play();
  const width = video.videoWidth || 1280;
  const height = video.videoHeight || 720;
  const out = canvas(width, height);
  const drawn = out.getContext("2d")!;
  const person = canvas(width, height);
  const kept = person.getContext("2d")!;
  const mask = canvas(1, 1);
  const shaped = mask.getContext("2d")!;
  let sure: ImageData | null = null;
  const blur = `blur(${Math.max(8, Math.round(height / 40))}px)`;
  const draw = (confidence: MPMask) => {
    const values = confidence.getAsFloat32Array();
    if (!sure || sure.width !== confidence.width || sure.height !== confidence.height) {
      mask.width = confidence.width;
      mask.height = confidence.height;
      sure = shaped.createImageData(confidence.width, confidence.height);
    }
    for (let at = 0; at < values.length; at++) sure.data[at * 4 + 3] = values[at]! * 255;
    shaped.putImageData(sure, 0, 0);
    kept.globalCompositeOperation = "copy";
    kept.drawImage(video, 0, 0, width, height);
    kept.globalCompositeOperation = "destination-in";
    kept.drawImage(mask, 0, 0, width, height);
    drawn.globalCompositeOperation = "copy";
    if (behind) {
      // The picture covers the frame, as a background does.
      const scale = Math.max(width / behind.naturalWidth, height / behind.naturalHeight);
      const [w, h] = [behind.naturalWidth * scale, behind.naturalHeight * scale];
      drawn.drawImage(behind, (width - w) / 2, (height - h) / 2, w, h);
    } else {
      drawn.filter = blur;
      drawn.drawImage(video, 0, 0, width, height);
      drawn.filter = "none";
    }
    drawn.globalCompositeOperation = "source-over";
    drawn.drawImage(person, 0, 0);
  };
  let going = true;
  let last = -1;
  const next = () => {
    if (!going) return;
    if (video.readyState >= 2 && video.currentTime !== last) {
      last = video.currentTime;
      found.segmentForVideo(video, tick(), (result) => {
        const masks = result.confidenceMasks ?? [];
        // One mask is the person; of two, the second is (the first the background).
        const one = masks[masks.length > 1 ? 1 : 0];
        if (one) draw(one);
      });
    }
    if ("requestVideoFrameCallback" in video) video.requestVideoFrameCallback(next);
    else window.setTimeout(next, 33);
  };
  next();
  const stream = out.captureStream(source.getSettings().frameRate ?? 30);
  const track = stream.getVideoTracks()[0]!;
  const stop = track.stop.bind(track);
  track.stop = () => {
    going = false;
    stop();
    source.stop();
    video.srcObject = null;
  };
  // A camera taken away ends its picture, as its own track would.
  source.addEventListener("ended", () => (track.stop(), track.dispatchEvent(new Event("ended"))));
  return stream;
}
