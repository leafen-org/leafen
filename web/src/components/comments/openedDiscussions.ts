import { useCallback, useMemo, useState } from "react";
import type { OpenCommentsDetail } from "./commentPanelEvents";

type Opened = {
  /** The database page they were opened on, where a view keeps them for the row it shows. */
  of?: string;
  /** The window of all the page's discussions ("모든 토론"), docked beside the page. */
  all: OpenCommentsDetail | null;
  /** One opening's own card or sheet: a block's threads, a new comment's field. `asked` is none for a database page's as they are. */
  one: { asked?: OpenCommentsDetail } | null;
};

const NONE: Opened = { all: null, one: null };

/**
 * What a page shows of its discussions. A new comment begun while the window
 * of them all is open leaves it open and the page where it is, and its
 * discussion comes into the window: held as one thing with the window, the
 * new comment's field took its place, and the window was gone once it was
 * sent or left. Another opening — a block's mark, words pressed — still
 * takes the window's place.
 */
export function useOpenedDiscussions() {
  const [opened, setOpened] = useState(NONE);
  /** Opens what `asked` asks; `beside`, the page's margin shows it itself. */
  const open = useCallback((asked?: OpenCommentsDetail, { beside = false, of }: { beside?: boolean; of?: string } = {}) => setOpened((now) => asked?.all
    ? { of, all: asked, one: null }
    : { of, all: asked?.compose && now.of === of ? now.all : null, one: beside ? null : { asked } }), []);
  const closeAll = useCallback(() => setOpened((now) => now.all ? { ...now, all: null } : now), []);
  const closeOne = useCallback(() => setOpened((now) => now.one ? { ...now, one: null } : now), []);
  const close = useCallback(() => setOpened(NONE), []);
  return useMemo(() => ({ ...opened, open, closeAll, closeOne, close }), [close, closeAll, closeOne, open, opened]);
}

export type OpenedDiscussions = ReturnType<typeof useOpenedDiscussions>;
