// A file's picture where a list or the details pane shows it large: the
// drive's small picture of it, or its kind's icon where there is none — or
// where the picture didn't come.
import { useRef, useState } from "react";
import type { DriveFile } from "../api";
import { serverPath } from "@leafen/shared-web/serverOrigin";
import { shownKind } from "../format";
import { KindIcon } from "../icons";
import { useOfficePicture } from "./officePictures";

export function Thumbnail({ file, size }: { file: DriveFile; size: number }) {
  const [gone, setGone] = useState<string | null>(null);
  const place = useRef<HTMLSpanElement>(null);
  const drawn = useOfficePicture(file, place);
  const link = file.hasThumbnail ? file.thumbnailLink : drawn;
  if (!link || gone === link) {
    return (
      <span className="thumbnail-kind" ref={place}>
        <KindIcon kind={shownKind(file)} color={file.folderColorRgb} size={size} shared={file.shared} limited={file.inheritedPermissionsDisabled} />
      </span>
    );
  }
  // Its address is the server's own, whole for other programs: the screens keep its path.
  const address = new URL(link, window.location.origin);
  return <img className="thumbnail" src={serverPath(address.pathname)} alt="" loading="lazy" decoding="async" draggable={false} onError={() => setGone(link)} />;
}
