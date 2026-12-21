import { useEffect, useState } from "react";
import { LeafenApiError } from "@/apiTransport";
import { ImageBrokenIcon } from "@/icons/leafen";
import { isOutsidePicture, pictureOriginalHref, useUnreadOutsidePicture } from "@/lib/outsidePictures";
import { serverOrigin } from "@/lib/serverOrigin";
import type { Session } from "@/types";
import { createUrlMetadataApi } from "@/urlMetadataApi";
import { urlMetadataErrorCodes } from "@/urlMetadataWire.generated";
import { blockItemText } from "./blockItemLabels";
import styles from "./editorStyles.generated.module.css";

// Where an image couldn't be loaded, a grey square the image's width shows a
// broken picture and what went wrong — "couldn't find" for one that is
// gone, "couldn't load" otherwise — over the address (a 404 and an address
// whose host has no address alike "couldn't find" over "example.com(오류
// 404)", a 500 and a 403 "couldn't load" over the host alone). There is no
// help link. A picture another site keeps is read by this server, never by
// the reader's browser (lib/outsidePictures.ts), so where the server couldn't
// the words say it was the server, or that its outside connections are off,
// and that line opens the original: only a press goes to the site, in a tab
// of its own that isn't told where it was pressed. Anyone who reads the page
// has it. The line is empty for this server's own file and for an address
// that is no web address.

// The server's own files answer the page's request; another site's answer
// can't be read here, so the server asks it whether anything is there
// (the URL metadata reader's "not found").
function useFailureStatus(url: string, session?: Session | null) {
  const [status, setStatus] = useState(0);
  useEffect(() => {
    setStatus(0);
    if (!url) return;
    let origin = "";
    try {
      origin = new URL(url, window.location.href).origin;
    } catch {
      return;
    }
    let live = true;
    const controller = new AbortController();
    if (origin === window.location.origin || origin === new URL(serverOrigin()).origin) {
      void fetch(url, { method: "HEAD", cache: "no-store" })
        .then((response) => { if (live && !response.ok) setStatus(response.status); })
        .catch(() => undefined);
    } else if (session && /^https?:$/u.test(new URL(url).protocol)) {
      void createUrlMetadataApi().readUrlMetadata(session, url, controller.signal).catch((error: unknown) => {
        if (live && error instanceof LeafenApiError && error.code === urlMetadataErrorCodes.notFound) setStatus(404);
      });
    }
    return () => { live = false; controller.abort(); };
  }, [url, session]);
  return status;
}

/**
 * `refused` is the server's error when it gave no address for its file — one
 * gone or damaged — shown at the server's own address. `session` lets the
 * server ask another site whether its picture is there.
 */
export function ImageLoadFailure({ url, refused = 0, session }: { url: string; refused?: number; session?: Session | null }) {
  const unread = useUnreadOutsidePicture(url);
  const fetched = useFailureStatus(refused || unread ? "" : url, session);
  const status = refused || unread?.failedStatus || fetched;
  const gone = status === 404 || status === 410;
  let host = "";
  try {
    const address = new URL(url || serverOrigin(), window.location.href);
    host = address.protocol === "http:" || address.protocol === "https:" ? address.host : "";
  } catch {
    host = "";
  }
  const message = blockItemText(gone ? "image.notFound" : unread?.off ? "image.serverKeepsIn" : unread ? "image.serverCouldNotRead" : "image.loadFailed");
  // Another site's refusal is named by its host alone, as the server that read it can't tell one from the next.
  const named = gone || !isOutsidePicture(url) ? status : 0;
  const original = pictureOriginalHref(url);
  return (
    <div className={styles.imageFailure} role="group" aria-label={message} data-image-failed={status || "unknown"}>
      <ImageBrokenIcon aria-hidden="true" />
      <div className={styles.imageFailureText}>
        <div>{message}</div>
        <div className={styles.imageFailureLink}>
          {original ? <a href={original} target="_blank" rel="noopener noreferrer" referrerPolicy="no-referrer" draggable={false}
            data-image-original="" onClick={(event) => event.stopPropagation()}>{blockItemText("image.openOriginal")}</a> : null}
        </div>
      </div>
      {host ? <div className={styles.imageFailureAddress}>{named ? blockItemText("image.failedAt", { host, status: named }) : host}</div> : null}
    </div>
  );
}
