// The window of Insert › Image › Camera: the computer's camera shown as it
// sees, and a press takes the picture it shows for the file. With no camera to
// show — none there, one another app holds, or one the browser wasn't let use —
// it says so; at a plain http address on the network, where a browser gives a
// page none, it says that.
import { useEffect, useRef, useState } from "react";
import { CloseIcon } from "@leafen/shared-web/icons";
import { t } from "./i18n";
import type { Picture } from "./menus/types";
import "./picture-windows.css";

export function CameraWindow({ onTaken, onClose }: { onTaken: (picture: Picture) => void; onClose: () => void }) {
  const video = useRef<HTMLVideoElement>(null);
  const [seeing, setSeeing] = useState<"starting" | "live" | "none">("starting");
  useEffect(() => {
    let live = true;
    let stream: MediaStream | null = null;
    const devices = navigator.mediaDevices;
    if (!devices?.getUserMedia) return void setSeeing("none");
    devices.getUserMedia({ video: true, audio: false }).then((got) => {
      if (!live) return got.getTracks().forEach((track) => track.stop());
      stream = got;
      if (video.current) video.current.srcObject = got;
      setSeeing("live");
    }, () => live && setSeeing("none"));
    // The camera is let go as the window goes, its light off.
    return () => {
      live = false;
      stream?.getTracks().forEach((track) => track.stop());
    };
  }, []);
  const take = () => {
    const shown = video.current;
    if (!shown?.videoWidth) return;
    const canvas = document.createElement("canvas");
    canvas.width = shown.videoWidth;
    canvas.height = shown.videoHeight;
    canvas.getContext("2d")?.drawImage(shown, 0, 0);
    onTaken({ name: "photo.jpg", mime: "image/jpeg", base64: canvas.toDataURL("image/jpeg", 0.92).replace(/^[^,]*,/u, "") });
  };
  return (
    <div className="scrim">
      <div className="dialog camera-window" role="dialog" aria-modal="true" aria-labelledby="camera-title"
        onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), onClose())}>
        <div className="picture-window-head">
          <h2 id="camera-title">{t("camera.title")}</h2>
          <button type="button" className="round small" aria-label={t("comments.close")} title={t("comments.close")} onClick={onClose}><CloseIcon /></button>
        </div>
        <div className="camera-view">
          <video ref={video} autoPlay playsInline muted hidden={seeing !== "live"} />
          {seeing === "none" && (
            <p className="camera-none" role="status">
              <strong>{t("camera.none")}</strong>
              <span>{t(window.isSecureContext ? "camera.noneWhat" : "camera.needsHttps")}</span>
            </p>
          )}
        </div>
        {seeing === "live" && (
          <div className="dialog-buttons">
            <button type="button" className="pill primary" autoFocus onClick={take}>{t("camera.take")}</button>
          </div>
        )}
      </div>
    </div>
  );
}
