// The column of buttons down the right of a presentation, as the original's: each a picture in a pill with its word
// under it, the column in the middle of what is under the file's name. The original's others make slides and pictures
// with its assistant, search stock pictures, or record and turn a presentation into a video with other services of its
// maker's, which Leafen hasn't: Upload is the one here, which puts a picture of the drive's on the slide.
import { FolderIcon } from "@leafen/shared-web/icons";
import { t } from "../i18n";
import { imageFromDrive } from "./slides";
import type { Do } from "./types";
import "./slide-rail.css";

export function SlideRail({ onDo }: { onDo: (act: Do) => void }) {
  return (
    // A press leaves the keys where they are, as the toolbar's.
    <nav className="slide-rail" aria-label={t("rail.insert")} onPointerDown={(event) => event.preventDefault()}>
      <button type="button" title={t("rail.drive")} aria-label={t("rail.drive")} onClick={() => onDo(imageFromDrive)}>
        <span><FolderIcon size={20} /></span>
        {t("rail.upload")}
      </button>
    </nav>
  );
}
