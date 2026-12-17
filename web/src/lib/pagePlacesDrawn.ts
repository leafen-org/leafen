// The places of a page drawn now, as they say themselves: its body
// (EditorSurface) and the place under its title its discussion is drawn in
// (CommentsPanel, inline). What asks for one finds it here, not through the
// screen: the body of a side peek, drawn after the page beside it, had every
// element of a page of 30,000 lines gone through first — some 3 ms at CPU ×2
// each time — and a title's ↓, looking for its discussion's field around it,
// went through that page once for each element around the title, some
// 200 ms in all.
const bodies = new Set<HTMLElement>();
const commentPlaces = new Set<HTMLElement>();

/** A page's body drawn from now until the call it gives back (EditorSurface). */
export function noteBodyDrawn(body: HTMLElement): () => void {
  bodies.add(body);
  return () => { bodies.delete(body); };
}

/**
 * The body drawn for a page under `scope` (the whole screen by default) —
 * the first on the screen where it is drawn there more than once — or null.
 */
export function pageBodyIn(pageId: string, scope: Node = document): HTMLElement | null {
  let first: HTMLElement | null = null;
  for (const body of bodies) {
    if (body === scope || body.getAttribute("data-editor-page") !== pageId || !body.isConnected || !scope.contains(body)) continue;
    if (!first || body.compareDocumentPosition(first) & Node.DOCUMENT_POSITION_FOLLOWING) first = body;
  }
  return first;
}

/**
 * The text of the body a title heads, in the same frame — the page's, a
 * peek's, a row page's —, ready to be written in; null with none drawn there
 * or one still being read.
 */
export function pageTextUnder(title: Element | null): HTMLElement | null {
  const frame = title?.closest("[data-page-scroll]");
  const body = frame && [...bodies].find((drawn) => frame.contains(drawn));
  if (!body || body.getAttribute("data-loading") === "true") return null;
  return body.querySelector<HTMLElement>('[data-native-editor-content][contenteditable="true"]');
}

/** A place a page's discussion is drawn in under its title, from now until the call it gives back (CommentsPanel). */
export function noteCommentPlaceDrawn(place: HTMLElement): () => void {
  commentPlaces.add(place);
  return () => { commentPlaces.delete(place); };
}

/** The places drawn for discussions under a page's title, by the address each is drawn at. */
export function commentPlacesDrawn(): HTMLElement[] {
  return [...commentPlaces].filter((place) => place.isConnected);
}
