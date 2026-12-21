import { useEffect, type ImgHTMLAttributes } from "react";
import { useOutsidePicture } from "@/lib/outsidePictures";

// What stands in a picture's room until it is known where it shows: a
// picture with no address takes no room in some browsers.
const NOT_YET = "data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7";

/**
 * A picture by its own address, wherever it is kept: one on another site is
 * shown by the server (lib/outsidePictures.ts). `onFail` hears that it can't
 * be had, from the server or as it loads.
 */
export function AddressPicture({ src, alt, onFail, ...rest }: Omit<ImgHTMLAttributes<HTMLImageElement>, "src" | "onError"> & {
  src: string; alt: string; onFail?(): void;
}) {
  const place = useOutsidePicture(src);
  const failed = (place?.failedStatus ?? 0) > 0;
  // Told once for each picture, whatever the place hands in as it draws again.
  // eslint-disable-next-line react-hooks/exhaustive-deps
  useEffect(() => { if (failed) onFail?.(); }, [failed, src]);
  return <img {...rest} src={place ? place.url || NOT_YET : src} alt={alt} onError={() => onFail?.()} />;
}
