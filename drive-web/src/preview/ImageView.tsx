// A picture, whole in the preview's frame; larger by the zoom, then moved
// about by dragging.
import { useLayoutEffect, useEffect, useRef, useState } from "react";
import { api } from "../api";
import { onlySeen, seenPicture } from "./seen";
import { failureOf, type ViewerProps } from "./viewer";

type Size = { width: number; height: number };

export function ImageView({ file, zoom, onDrawn, onFailed, onNatural, room }: ViewerProps & { room: Size; onNatural?: (size: Size) => void }) {
  const [address, setAddress] = useState<string | null>(null);
  const [size, setSize] = useState<{ width: number; height: number } | null>(null);
  const tell = useRef({ onDrawn, onFailed });
  tell.current = { onDrawn, onFailed };
  useEffect(() => {
    let live = true;
    setAddress(null);
    setSize(null);
    let drawn = "";
    const opened = onlySeen(file) ? seenPicture(file).then((found) => (drawn = found)) : api.contentLink(file.id);
    opened.then((found) => (live ? setAddress(found) : URL.revokeObjectURL(drawn)), (error: unknown) => live && tell.current.onFailed(failureOf(error)));
    return () => {
      live = false;
      if (drawn) URL.revokeObjectURL(drawn);
    };
  }, [file.id, file.headRevisionId]);
  const fit = size ? Math.min(1, room.width / size.width, room.height / size.height) : 0;
  const width = size ? Math.max(1, size.width * fit * (zoom / 100)) : undefined;
  useLayoutEffect(() => {
    if (size) tell.current.onDrawn();
  }, [size, width]);
  if (!address) return null;
  return (
    <img
      className="pv-image"
      data-page={0}
      src={address}
      alt={file.name}
      draggable={false}
      style={size ? { width, height: (width ?? 0) * (size.height / size.width) } : { visibility: "hidden" }}
      onLoad={(event) => {
        // A drawing that names no size of its own is shown at the frame's.
        const { naturalWidth, naturalHeight } = event.currentTarget;
        const natural = naturalWidth && naturalHeight ? { width: naturalWidth, height: naturalHeight } : { width: room.width, height: room.height };
        setSize(natural);
        onNatural?.(natural);
      }}
      onError={() => tell.current.onFailed()}
    />
  );
}
