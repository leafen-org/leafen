// What a file drawn to read links with but the browser doesn't: a sheet's cell, what stands over the cells (a picture, a
// shape, a chart), and a document's picture, which has no look of a link. The page is told what of them the pointer rests
// on or presses, and where that stands; whether its address may be followed, and the box it is shown in, are the page's
// (shared-web linkBoxes.ts, or frameLinks.ts round a frame). A link of words to somewhere else is the browser's, as the
// page has it; one to a place in the file is gone to here, as another file on the page may have a place of that name.

const DRAWN = "img, svg, canvas";
/** Whether a link shows nothing but a picture. */
const pictureAlone = (link) => !link.textContent.trim() && Boolean(link.querySelector(DRAWN));

/** What of the file `target` is in that links: its element, and where it leads: `to` an address, or a `place` in the file. */
function linkedOf(root, target) {
  const link = target.closest("a[href]");
  if (link && root.contains(link)) {
    if (!pictureAlone(link)) return null;
    const to = link.getAttribute("href");
    return { element: link.querySelector(DRAWN), leads: to.startsWith("#") ? { place: { ref: to, words: to.slice(1) } } : { to } };
  }
  const thing = target.closest(".thing");
  if (thing) return { element: thing, leads: thing.leads };
  const cell = target.closest("td[data-r]");
  return cell && { element: cell, words: true, leads: root.sheetRead?.link?.(Number(cell.dataset.r), Number(cell.dataset.c)) };
}

/** Where a thing stands as far as what scrolls it shows it, a cell by its words where it has any; null out of view. */
function placeOf(root, element, words) {
  if (!element.isConnected) return null;
  const [held, view] = [element.getBoundingClientRect(), (element.closest(".grid") ?? root).getBoundingClientRect()];
  if (held.bottom <= view.top || held.top >= view.bottom || held.right <= view.left || held.left >= view.right) return null;
  const range = document.createRange();
  range.selectNodeContents(element);
  const said = words ? range.getBoundingClientRect() : held;
  const [shown, within] = said.width ? [said, words ? held : view] : [held, held];
  const [left, top] = [Math.max(shown.left, within.left), words ? shown.top : Math.max(shown.top, within.top)];
  return new DOMRect(left, top, Math.max(0, Math.min(shown.right, within.right) - left), Math.max(0, Math.min(shown.bottom, within.bottom) - top));
}

/** Goes to a place in the file a link of it names. */
export function goInFile(root, ref) {
  if (!ref.startsWith("#")) return void root.bookRead?.go(ref);
  root.querySelector(`[id="${CSS.escape(ref.slice(1))}"]`)?.scrollIntoView();
}

const followed = new WeakMap();

/**
 * Tells the page of what links in `root`: `links.over(link)` as the pointer comes to rest on one, null as it leaves it,
 * `links.press(link)` as one is pressed, null as anything else is, and `links.close()` as a key is. A chosen cell that
 * links is pressed by Enter, `links.press(link, true)`, and followed by Alt+Enter, `links.follow(link)`. One the page says
 * it follows (`links.may(address)`) is shown to be one by the pointer alone. Drawn into anew, a place tells the page of its last drawing.
 */
export function followLinked(root, links) {
  followed.get(root)?.close();
  const had = followed.has(root);
  followed.set(root, links);
  if (had) return;
  const told = () => followed.get(root);
  const linkOf = (target) => {
    const found = target instanceof Element ? linkedOf(root, target) : null;
    const { to, place } = found?.leads ?? {};
    if (!place && !(to && told().may(to))) return null;
    return { key: found.element, to, place, at: () => placeOf(root, found.element, found.words), go: () => goInFile(root, place.ref) };
  };
  let on = null;
  const rest = (link) => {
    if (link?.key === on?.key) return;
    on?.key.style.removeProperty("cursor");
    on = link;
    link?.key.style.setProperty("cursor", "pointer");
    told().over(link);
  };
  root.addEventListener("pointermove", (event) => {
    if (event.pointerType !== "mouse" || event.buttons) return;
    const link = linkOf(event.target);
    const at = link?.at();
    rest(at && event.clientX >= at.left && event.clientX <= at.right && event.clientY >= at.top && event.clientY <= at.bottom ? link : null);
  });
  root.addEventListener("pointerleave", () => rest(null));
  // Pressed, once the cell is chosen, which may move the sheet to it.
  root.addEventListener("click", (event) => {
    const link = linkOf(event.target);
    const words = link ? null : event.target.closest("a[href^='#']");
    if (words || (link && event.target.closest("a[href]"))) event.preventDefault();
    if (words) goInFile(root, words.getAttribute("href"));
    told().press(link);
  });
  // Escape is the page's, which knows whether it closes the box alone.
  root.addEventListener("keydown", (event) => {
    const { key, altKey, shiftKey, ctrlKey, metaKey, repeat } = event;
    const cell = key === "Enter" && !shiftKey && !ctrlKey && !metaKey ? event.target.closest(".grid")?.querySelector("td.chosen") : null;
    const link = cell && linkOf(cell);
    if (!link) return void (key === "Escape" || told().close());
    event.preventDefault();
    if (repeat) return;
    // Scrolled away since it was chosen, it comes in sight, as its box stands by it.
    cell.scrollIntoView({ block: "nearest", inline: "nearest" });
    if (!altKey) told().press(link, true);
    else if (link.place) link.go();
    else told().follow(link);
  });
}
