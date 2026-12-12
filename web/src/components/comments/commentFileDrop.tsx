import { type HTMLAttributes, type RefObject, useCallback, useRef, useState } from "react";
import { useFileDrop } from "@/lib/fileDropTarget";
import styles from "./CommentFileDrop.module.css";

/**
 * A comment being written or a discussion takes the files dragged onto it as
 * that comment's files: a new comment's box, a reply's — the whole discussion it
 * is under, its comments' words too — and an edit's take them as the files
 * the paperclip or a paste gives (CommentAttachmentDraft add), never the page
 * under them as a file block. While a file is over one, a 14% blue veil lies
 * over all of it, the innermost one alone: an edit's over its own box, not
 * its discussion's. Without `take` it lets the drag go by to what is under it.
 * `held` is a ref of the caller's own to the same element.
 */
export function useCommentFileDrop<T extends HTMLElement>(take: ((files: File[]) => void) | undefined,
  held?: RefObject<T | null>) {
  const [over, setOver] = useState(false);
  const latest = useRef(take);
  latest.current = take;
  const dropRef = useFileDrop((files) => latest.current?.(files), {
    canDrop: (types) => latest.current !== undefined && types.includes("Files"),
    onOver: setOver,
  });
  const ref = useCallback((element: T | null) => {
    if (held) held.current = element;
    const stop = dropRef(element);
    return () => {
      if (held) held.current = null;
      stop?.();
    };
  }, [dropRef, held]);
  return {
    /** The element that takes the files; the veil is drawn within it. */
    ref,
    className: styles.place,
    veil: over ? <span className={styles.veil} aria-hidden="true" data-comment-file-drop-veil /> : null,
  };
}

const takesNothing = () => {};

/**
 * A discussion's box that shows no reply box to give dropped files to — a
 * resting card beside the page: it takes them, its veil over it, and they go
 * nowhere, not into the page under it. Pressed, the card opens to its reply box, which
 * takes them.
 */
export function CommentFileDropBox({ className, children, ...rest }: HTMLAttributes<HTMLDivElement>) {
  const drop = useCommentFileDrop<HTMLDivElement>(takesNothing);
  return <div ref={drop.ref} className={`${className ?? ""} ${drop.className}`} {...rest}>{children}{drop.veil}</div>;
}
