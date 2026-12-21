// The "×" every corner card of the services closes by: the early-access
// card (earlyAccess.tsx), the line that says who a link signed in
// (signedInByLink.ts) and the new-version card (newBuildCard.ts), drawn
// without React for the screens that have none (the app platform's frame).

/** The "×": two crossing lines in the text's colour. */
export function closeMark(): SVGSVGElement {
  const space = "http://www.w3.org/2000/svg";
  const mark = document.createElementNS(space, "svg");
  mark.setAttribute("viewBox", "0 0 16 16");
  mark.setAttribute("width", "16");
  mark.setAttribute("height", "16");
  mark.setAttribute("aria-hidden", "true");
  const lines = document.createElementNS(space, "path");
  lines.setAttribute("d", "M4 4l8 8M12 4l-8 8");
  lines.setAttribute("stroke", "currentColor");
  lines.setAttribute("stroke-width", "1.5");
  lines.setAttribute("stroke-linecap", "round");
  lines.setAttribute("fill", "none");
  mark.append(lines);
  return mark;
}
