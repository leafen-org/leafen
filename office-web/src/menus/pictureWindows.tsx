// Insert › Image's windows over an editor, one way for every editor: a
// picture chosen from the drive, taken with the computer's camera, or read
// from an address, handed to what the line puts it in the file with.
import { useCallback, useState, type ReactNode } from "react";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { base64Of } from "../base64";
import { CameraWindow } from "../CameraWindow";
import { OpenFile } from "../OpenFile";
import { UrlPicture } from "../UrlPicture";
import type { MessageKey } from "../i18n";
import type { DriveFile, Picture } from "./types";

/** The pictures Insert › Image › Drive offers, as the engines take them. */
export const pictureTypes = ["image/png", "image/jpeg", "image/gif", "image/webp", "image/bmp", "image/svg+xml"];

type Then = (picture: Picture) => unknown;
type Where = "drive" | "camera" | "url";
/** A file of the drive asked for: of these types, under this title, handed with its bytes. */
type Wanted = { types: string[]; title: MessageKey; then: (file: DriveFile, bytes: Uint8Array) => unknown };

/** `types` are those a picture from the drive may be: the engine's. */
export function usePictureWindows(failed: () => void, types: string[] = pictureTypes): {
  drivePicture: (then: Then) => void;
  cameraPicture: (then: Then) => void;
  urlPicture: (then: Then) => void;
  /** Any file of the drive of the types given, as File › Import picks one. */
  driveFile: (types: string[], title: MessageKey, then: Wanted["then"]) => void;
  windows: ReactNode;
} {
  const [wanted, setWanted] = useState<Wanted | null>(null);
  const driveFile = useCallback((types: string[], title: MessageKey, then: Wanted["then"]) => setWanted({ types, title, then }), []);
  const [picking, setPicking] = useState<{ where: Where; then: Then } | null>(null);
  const drivePicture = useCallback((then: Then) => setPicking({ where: "drive", then }), []);
  const cameraPicture = useCallback((then: Then) => setPicking({ where: "camera", then }), []);
  const urlPicture = useCallback((then: Then) => setPicking({ where: "url", then }), []);
  const close = () => setPicking(null);
  const put = (picture: Picture) => {
    const then = picking?.then;
    setPicking(null);
    void then?.(picture);
  };
  let windows: ReactNode = null;
  if (wanted) {
    windows = (
      <OpenFile kind="spreadsheets" types={wanted.types} title={wanted.title} language={document.documentElement.lang} onClose={() => setWanted(null)}
        onOpen={(file) => {
          const then = wanted.then;
          setWanted(null);
          void fetchSignedIn(`/drive/v3/files/${encodeURIComponent(file.id)}?alt=media`).then(async (answer) => {
            if (!answer.ok) return failed();
            await then(file, new Uint8Array(await answer.arrayBuffer()));
          }, failed);
        }} />
    );
  } else if (picking?.where === "drive") {
    windows = (
      <OpenFile kind="document" types={types} title="insert.imageDrive" language={document.documentElement.lang} onClose={close}
        onOpen={(file) => {
          const then = picking.then;
          setPicking(null);
          void fetchSignedIn(`/drive/v3/files/${encodeURIComponent(file.id)}?alt=media`).then(async (answer) => {
            if (!answer.ok) return failed();
            await then({ name: file.name, mime: file.mimeType, base64: await base64Of(await answer.blob()) });
          }, failed);
        }} />
    );
  } else if (picking?.where === "camera") windows = <CameraWindow onTaken={put} onClose={close} />;
  else if (picking?.where === "url") windows = <UrlPicture onPicked={put} onClose={close} />;
  return { drivePicture, cameraPicture, urlPicture, driveFile, windows };
}
