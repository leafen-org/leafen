// A shared drive's picture: its theme of the gallery, or the one its
// managers cut from an image — a square by its name, a round one in a list.
import { serverPath } from "@leafen/shared-web/serverOrigin";
import type { SharedDrive } from "../api";

type Themed = Pick<SharedDrive, "themeId" | "colorRgb" | "backgroundImageLink">;

/** `fill`: as large as its place, as a tile's picture. */
export function DriveFace({ drive, size, round = false, fill = false }: { drive: Themed; size?: number; round?: boolean; fill?: boolean }) {
  const image = drive.backgroundImageLink;
  return (
    <span
      className={`drive-face${round ? " round" : ""}${fill ? " fill" : ""}${image ? "" : ` theme-${drive.themeId ?? "sky"}`}`} aria-hidden
      style={{ ...(fill ? {} : { width: size, height: size }), ...(image ? { backgroundImage: `url("${serverPath(image)}")` } : {}) }}
    />
  );
}
