// A sheet's zoom where the light view reads an Excel file (light.js), at the
// end of the bar above it: zoom out, the percent it is drawn at with the
// offered percents in a menu under it, and zoom in, which goes on past them to
// 400% — the zoom Leafen's file preview has in its window's head, which this
// window's head, Leafen's, doesn't have. The sheet's own bar under it keeps
// only the sheets. The editor, once it shows, has its own zoom.

/** The percents offered in the menu. */
const OFFERED = [50, 75, 90, 100, 125, 150, 200];
/** Zoom in goes on past the offered ones, up to the most. */
const STEPS_IN = [...OFFERED, 250, 300, 400];

const zoomIn = (percent) => STEPS_IN.find((value) => value > percent) ?? percent;
/** Zoom out goes to the offered one under it, so one past them comes back to 200%. */
const zoomOut = (percent) => [...OFFERED].reverse().find((value) => value < percent) ?? percent;

const SVG = "http://www.w3.org/2000/svg";

// A magnifier with a minus, or a plus, or a small chevron, drawn in the text's color.
function mark(kind) {
  const svg = document.createElementNS(SVG, "svg");
  svg.setAttribute("viewBox", "0 0 20 20");
  svg.setAttribute("aria-hidden", "true");
  svg.classList.add(kind === "chevron" ? "chevron" : "magnifier");
  const line = (d) => {
    const path = document.createElementNS(SVG, "path");
    path.setAttribute("d", d);
    svg.append(path);
  };
  if (kind === "chevron") {
    line("M6 8.5l4 4 4-4");
    return svg;
  }
  const lens = document.createElementNS(SVG, "circle");
  Object.entries({ cx: "8.5", cy: "8.5", r: "5.5" }).forEach(([name, value]) => lens.setAttribute(name, value));
  svg.append(lens);
  line("M12.5 12.5L17 17");
  line("M6 8.5h5");
  if (kind === "in") line("M8.5 6v5");
  return svg;
}

/**
 * The zoom for a sheet `zoomTo` draws at (a fraction, 1 for 100%), in `say`'s
 * words (zoom, zoomIn, zoomOut). `opening` is told as its menu opens, which
 * then has Escape to itself. Answers the control to put in place, and how to
 * take it away with its menu.
 */
export function sheetZoom(say, zoomTo, { opening = () => {} } = {}) {
  let percent = 100;
  const box = Object.assign(document.createElement("span"), { className: "sheetZoom" });
  const step = (kind, name) => {
    const button = Object.assign(document.createElement("button"), { type: "button", className: "zoomStep" });
    button.setAttribute("aria-label", name);
    button.title = name;
    button.append(mark(kind));
    return button;
  };
  const out = step("out", say.zoomOut);
  const into = step("in", say.zoomIn);
  const trigger = Object.assign(document.createElement("button"), { type: "button", className: "zoomPercent" });
  trigger.setAttribute("aria-label", say.zoom);
  trigger.setAttribute("aria-haspopup", "menu");
  trigger.setAttribute("aria-expanded", "false");
  const shown = document.createElement("span");
  trigger.append(shown, mark("chevron"));
  box.append(out, trigger, into);

  const set = (value) => {
    percent = value;
    shown.textContent = `${value}%`;
    out.disabled = zoomOut(value) === value;
    into.disabled = zoomIn(value) === value;
    zoomTo(value / 100);
  };
  // A press on the steps leaves the focus where it was, so the keys still
  // move about the sheet.
  for (const button of [out, into]) button.addEventListener("mousedown", (event) => event.preventDefault());
  out.addEventListener("click", () => set(zoomOut(percent)));
  into.addEventListener("click", () => set(zoomIn(percent)));

  let menu = null;
  let back = null;
  const close = ({ focus = true } = {}) => {
    if (!menu) return;
    menu.remove();
    menu = null;
    trigger.setAttribute("aria-expanded", "false");
    removeEventListener("pointerdown", outside, true);
    removeEventListener("resize", closeQuietly);
    if (focus && back?.isConnected) back.focus({ preventScroll: true });
  };
  const closeQuietly = () => close({ focus: false });
  const outside = (event) => {
    if (menu && !menu.contains(event.target) && !trigger.contains(event.target)) close({ focus: false });
  };
  // Opened with the pointer, no row is lit until the pointer or a key moves
  // over one; the percent it is at has its ✓.
  const open = (byKey) => {
    back = document.activeElement instanceof HTMLElement && document.activeElement !== document.body ? document.activeElement : trigger;
    menu = Object.assign(document.createElement("div"), { className: "zoomMenu", tabIndex: -1 });
    menu.setAttribute("role", "menu");
    menu.setAttribute("aria-label", say.zoom);
    const rows = OFFERED.map((value) => {
      const row = Object.assign(document.createElement("button"), { type: "button", className: "zoomChoice", tabIndex: -1 });
      row.setAttribute("role", "menuitemradio");
      row.setAttribute("aria-checked", String(value === percent));
      row.append(Object.assign(document.createElement("span"), { textContent: `${value}%` }));
      if (value === percent) row.append(Object.assign(document.createElement("span"), { className: "check", textContent: "✓" }));
      row.addEventListener("click", () => {
        close();
        if (value !== percent) set(value);
      });
      row.addEventListener("pointermove", () => { if (document.activeElement !== row) row.focus({ preventScroll: true }); });
      return row;
    });
    menu.append(...rows);
    menu.addEventListener("keydown", (event) => {
      if (event.isComposing) return;
      const at = rows.indexOf(document.activeElement);
      const go = (index) => rows[(index + rows.length) % rows.length].focus({ preventScroll: true });
      if (event.key === "Escape" || event.key === "Tab") close();
      else if (event.key === "ArrowDown") go(at < 0 ? 0 : at + 1);
      else if (event.key === "ArrowUp") go(at < 0 ? rows.length - 1 : at - 1);
      else if (event.key === "Home") go(0);
      else if (event.key === "End") go(rows.length - 1);
      else if ((event.key === "Enter" || event.key === " ") && at >= 0) rows[at].click();
      else return;
      event.preventDefault();
    });
    document.body.append(menu);
    // Centred 4px under the percent, inside the window.
    const place = trigger.getBoundingClientRect();
    const size = menu.getBoundingClientRect();
    menu.style.top = `${Math.round(place.bottom + 4)}px`;
    menu.style.left = `${Math.round(Math.min(innerWidth - size.width - 8, Math.max(8, place.left + place.width / 2 - size.width / 2)))}px`;
    trigger.setAttribute("aria-expanded", "true");
    addEventListener("pointerdown", outside, true);
    addEventListener("resize", closeQuietly);
    opening();
    if (byKey) rows[Math.max(0, OFFERED.indexOf(percent))].focus({ preventScroll: true });
    else menu.focus({ preventScroll: true });
  };
  trigger.addEventListener("mousedown", (event) => event.preventDefault());
  trigger.addEventListener("click", (event) => {
    if (menu) close();
    else open(event.detail === 0);
  });
  set(100);
  return { element: box, remove() { close({ focus: false }); box.remove(); } };
}
