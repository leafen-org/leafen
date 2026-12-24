// A picture another site keeps that this server couldn't give: a small quiet
// box says it was the server that couldn't read it — or that its outside
// connections are off — and opens the picture itself, as a page's does. Only a
// press goes to the site, in a tab of its own that isn't told where it was
// pressed.
import { serverOrigin } from "@leafen/shared-web/serverOrigin";

import * as I from "./icons";
import { words } from "./words";

/** A picture's own web address, "" for one of this server's and for an address of another kind. */
export function originalOf(address?: string | null): string {
  try {
    const at = new URL(address?.trim() ?? "");
    return /^https?:$/.test(at.protocol) && at.origin !== serverOrigin() && at.origin !== window.location.origin ? at.href : "";
  } catch {
    return "";
  }
}

export function PictureNotRead({ original, alt, off }: { original: string; alt: string; off: boolean }) {
  const t = words();
  return (
    <span className="m-picture-not-read" data-picture-not-read="">
      <I.BrokenPicture size={16} />
      <span>
        {alt && <strong>{alt}</strong>}
        <span>{t(off ? "pictureKeptIn" : "pictureNotRead")}</span>
        <a href={original} target="_blank" rel="noopener noreferrer" referrerPolicy="no-referrer" onClick={(event) => event.stopPropagation()}>
          {t("openOriginalPicture")}
        </a>
      </span>
    </span>
  );
}
