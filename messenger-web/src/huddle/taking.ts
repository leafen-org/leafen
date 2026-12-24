// The microphone and the camera taken for a huddle, as the reader set them.
import { prefNow } from "../myPrefs";
import { cameraWith, huddleBackdrop } from "./background";

const exactly = (id?: string) => (id ? { deviceId: { ideal: id } } : {});

// Its gain and noise kept as the reader chose (환경설정 › 오디오 및 비디오, each on as it comes).
export const takeMic = (mic?: string) =>
  navigator.mediaDevices.getUserMedia({
    audio: { ...exactly(mic), echoCancellation: true, noiseSuppression: prefNow("huddle_noise") !== "false", autoGainControl: prefNow("huddle_auto_gain") !== "false" },
  });
// Its background blurred where the reader asked (환경설정 › 오디오 및 비디오).
export const takeCamera = (camera?: string) => cameraWith({ ...exactly(camera), width: { ideal: 1280 }, height: { ideal: 720 }, frameRate: { ideal: 30 } }, huddleBackdrop());
