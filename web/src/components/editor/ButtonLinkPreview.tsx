import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { AddressPicture } from "@/components/AddressPicture";
import { LinkIcon } from "@/icons/leafen";
import { hoverCardAnchor, listenHoverCardKeys } from "@/lib/hoverCard";
import { placeAround, popoverPlacementStyle, usePopoverPlacement, type PopoverRect } from "@/lib/popoverPlacement";
import { mouseBringsTips } from "@/lib/tipTiming";
import type { Session } from "@/types";
import { createUrlMetadataApi } from "@/urlMetadataApi";
import styles from "./LinkMentionPreview.module.css";

const SHOW_AFTER_MS = 500;
// A button whose first step opens a link names it (buttonFirstLink): a page's
// button and a database's button value alike.
const BUTTON = "[data-button-link]";
const KEPT_READS = 50;

type Facts = { title: string; description: string; iconUrl: string };
type Shown = { element: HTMLElement; anchor: PopoverRect; url: string; facts: Facts };

// Each link's page read once while the app is open, the last few kept, so the
// pointer back on a button shows its card at once.
const reads = new Map<string, Promise<Facts>>();
function factsOf(session: Session, url: string): Promise<Facts> {
  const kept = reads.get(url);
  if (kept) return kept;
  const read = createUrlMetadataApi().readUrlMetadata(session, url).then(({ metadata }) => ({
    title: metadata.title?.trim() ?? "",
    description: metadata.description?.trim() ?? "",
    iconUrl: metadata.iconUrl && /^https?:/iu.test(metadata.iconUrl) ? metadata.iconUrl : "",
  }), () => ({ title: "", description: "", iconUrl: "" }));
  reads.set(url, read);
  if (reads.size > KEPT_READS) reads.delete(reads.keys().next().value!);
  return read;
}

/**
 * The card a button whose first step opens a link shows while the pointer
 * rests on it half a second: where that link goes before it is pressed, as
 * an outside page's mention card shows it — 6px under the button from its
 * start, 280px, the page's title (14px/600, two lines) and description
 * (12px, three lines) where its page gives them, then the site's icon and
 * host; a page that can't be read, its host alone. It is no place to stop:
 * the pointer leaving the button, onto the card too, or a press, a scroll
 * or Escape ends it.
 */
export function ButtonLinkPreview({ session }: { session: Session }) {
  const [shown, setShown] = useState<Shown | null>(null);
  const cardRef = useRef<HTMLDivElement>(null);
  const live = useRef<HTMLElement | null>(null);

  useEffect(() => {
    let timer = 0, turn = 0;
    const hide = () => { window.clearTimeout(timer); turn += 1; live.current = null; setShown(null); };
    function over(event: MouseEvent) {
      // A tap brings no card: a touch screen has no pointer to rest (mouseBringsTips).
      if (!mouseBringsTips(event)) return;
      const button = event.target instanceof Element ? event.target.closest<HTMLElement>(BUTTON) : null;
      if (button && button === live.current) return;
      if (live.current) hide();
      const url = button?.dataset.buttonLink ?? "";
      if (!button || !url) return;
      live.current = button;
      const mine = turn, facts = factsOf(session, url);
      timer = window.setTimeout(() => void facts.then((found) => {
        const anchor = mine === turn && button.isConnected ? hoverCardAnchor(button) : null;
        if (anchor) setShown({ element: button, anchor, url, facts: found });
      }), SHOW_AFTER_MS);
    }
    const end = () => { if (live.current) hide(); };
    document.addEventListener("mouseover", over);
    document.addEventListener("mousedown", end, true);
    window.addEventListener("scroll", end, true);
    const keys = listenHoverCardKeys(() => live.current, hide);
    return () => {
      window.clearTimeout(timer);
      document.removeEventListener("mouseover", over);
      document.removeEventListener("mousedown", end, true);
      window.removeEventListener("scroll", end, true);
      keys();
    };
  }, [session]);

  const place = usePopoverPlacement(cardRef, shown ? (size, viewport) => placeAround(
    shown.anchor, size, viewport, { gap: 6, minHeight: size.height },
  ) : null, [shown], undefined, { kind: "hovercard" });
  if (!shown || typeof document === "undefined") return null;
  const { facts, url } = shown;
  return createPortal(
    <div ref={cardRef} className={`${styles.card} ${styles.passive}`} role="tooltip" data-button-link-preview=""
      style={popoverPlacementStyle(place)}>
      <div className={styles.body}>
        {facts.title ? <div className={styles.title}>{facts.title}</div> : null}
        {facts.description ? <div className={styles.description}>{facts.description}</div> : null}
        <div className={styles.site}>
          {facts.iconUrl ? <AddressPicture className={styles.siteIcon} src={facts.iconUrl} alt="" draggable={false} />
            : <LinkIcon size="small" className={styles.siteLink} aria-hidden="true" />}
          <span className={styles.host}>{hostOf(url)}</span>
        </div>
      </div>
    </div>,
    document.body,
  );
}

/** The link's host as the card's foot names it, without "www.". */
function hostOf(url: string) {
  try {
    return new URL(url).hostname.replace(/^www\./iu, "") || url;
  } catch {
    return url;
  }
}
