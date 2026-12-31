import { ShowsWhenConnected } from "../ShowsWhenConnected";
import { useEffect, useState } from "react";
import { AddressPicture } from "@/components/AddressPicture";
import type { useImageLoadFailure } from "@/lib/imageLoadFailure";
import { pictureShownAt } from "@/lib/outsidePictures";
import type { Session } from "@/types";
import { ImageLoadFailure } from "./ImageLoadFailure";
import { blockTypeForPastedAssetUrl } from "./mediaEmbeds";
import pictureStyles from "./LinkedPictureFrame.module.css";
import styles from "./editorStyles.generated.module.css";

/**
 * What a plain link's embed frames: a picture or a page. A picture's
 * address whose link was read as the embed was made — the box the read gave
 * it — is drawn as the picture over the whole frame — "center / cover
 * no-repeat", cut to the frame from its middle — on no ground of its own, a
 * link that opens the address in a new tab ("base target _blank"), where a
 * page's address is framed as the page (a 284 × 200 frame in a 300 × 216
 * block for "dummyimage.com/300x200", 84 × 100 for "httpbin.org/image/png").
 * The picture loads as any other site's does (lib/outsidePictures.ts). An embed whose link no one read —
 * page Markdown's or an import's, across the column 320 high — frames an
 * address with no file ending as the page it is, whatever it answers with:
 * a picture shows as the browser shows one in a frame, one whose site
 * refuses frames (X-Frame-Options, as dummyimage.com's) as the browser's
 * broken page.
 */
export type FramedKind = "picture" | "page";

// Each address's answer, kept while the app runs, so a frame drawn again
// knows at once, and the reads still under way.
const known = new Map<string, FramedKind>();
const reading = new Map<string, Promise<FramedKind>>();
// A read not answered by then frames the address as a page meanwhile; a
// picture that loads later still takes its frame.
const READ_WAIT_MS = 3000;

/** Tries the address once as a picture, as the page would load it: another site's where the server shows it. */
function readFramedKind(url: string) {
  let pending = reading.get(url);
  if (!pending) {
    pending = pictureShownAt(url).then((shown) => new Promise<FramedKind>((resolve) => {
      if (!shown) { resolve("page"); return; }
      const image = new Image();
      image.onload = () => resolve(image.naturalWidth > 0 && image.naturalHeight > 0 ? "picture" : "page");
      image.onerror = () => resolve("page");
      image.referrerPolicy = "no-referrer";
      image.src = shown;
    })).then((kind) => {
      known.set(url, kind);
      reading.delete(url);
      return kind;
    });
    reading.set(url, pending);
  }
  return pending;
}

/** A picture's file ending says so without a read; another known file's ending frames it as a page. */
function endingKind(url: string): FramedKind | undefined {
  const kind = blockTypeForPastedAssetUrl(url);
  return kind === "image" ? "picture" : kind ? "page" : undefined;
}

/**
 * What the frame of a plain link's embed shows for `url`: undefined while the
 * address is first read (the frame stays empty while it is read), which is
 * only where its link was read as it was made (`linkRead`); another's frames
 * the address by its file ending, a page without one. An empty `url` is no
 * plain link: its frame is a page.
 */
export function useFramedKind(url: string, linkRead: boolean): FramedKind | undefined {
  const settled: FramedKind | undefined = !url ? "page" : endingKind(url) ?? (!linkRead ? "page" : known.get(url));
  const [read, setRead] = useState<{ url: string; kind: FramedKind } | null>(null);
  useEffect(() => {
    if (settled) return undefined;
    let live = true;
    const wait = window.setTimeout(() => {
      if (live) setRead((current) => current?.url === url ? current : { url, kind: "page" });
    }, READ_WAIT_MS);
    void readFramedKind(url).then((kind) => {
      window.clearTimeout(wait);
      if (live) setRead({ url, kind });
    });
    return () => {
      live = false;
      window.clearTimeout(wait);
    };
  }, [url, settled]);
  return settled ?? (read?.url === url ? read.kind : undefined);
}

/** The picture a plain link's embed frames, over the whole frame. */
export function LinkedPictureFrame({ url, label }: { url: string; label: string }) {
  return (
    <a className={styles.linkedPicture} href={url} target="_blank" rel="noopener noreferrer" aria-label={label}
      draggable={false}>
      <AddressPicture src={url} alt="" loading="lazy" referrerPolicy="no-referrer" draggable={false} />
    </a>
  );
}

/**
 * Whether a plain link's embed draws its picture at the picture's own size
 * (LinkedPictureOwnSize): its address ends as a picture's and the embed has
 * no size of its own — no height, as one page Markdown, an import or the
 * block API made keeps none (a box's width alone, from the block API, still
 * leaves the picture its own size inside it). One sized since, or whose
 * picture the server read at its making, keeps its frame.
 */
export function pictureAtOwnSize(url: string, sized: boolean) {
  return !sized && Boolean(url) && blockTypeForPastedAssetUrl(url) === "image";
}

/** The class its frame takes then: hugging the picture, a failure across the frame's width. */
export const ownSizeFrameClass = pictureStyles.ownSize;

/**
 * Such an embed's picture, as a picture block draws one at its own size: no
 * wider than its frame, at the frame's start, 300 × 200 drawn 300 × 200 and
 * 1200 × 900 drawn across a 704 frame 704 × 528. One that will not load
 * draws the picture block's failure, a square the frame's width ("couldn't
 * find" over its host and error for a 404: 704 × 704 across the column, 384
 * × 384 in the block API's 400 box), with no handles to size it.
 */
export function LinkedPictureOwnSize({ url, session, failure }: { url: string; session?: Session | null;
  failure: ReturnType<typeof useImageLoadFailure> }) {
  if (failure.away) return <ShowsWhenConnected boxed />;
  if (failure.failed) return <ImageLoadFailure url={url} session={session} />;
  return <AddressPicture className={pictureStyles.picture} src={url} alt="" referrerPolicy="no-referrer" draggable={false} onFail={failure.fail} />;
}
