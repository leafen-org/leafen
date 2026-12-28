// The icons a sheet's rules put before a number in the light view (light-sheet-more.js): each of a set's, from the one for
// the least on, a shape and its color, drawn 16 by 16.
const [RED, YELLOW, GREEN, GREY, DARK, BLUE] = ["#d9372b", "#f0b429", "#2e9e4f", "#8a8f94", "#33373b", "#2f7fd6"];
const [LEAN, CLIMB] = ["#d97a2b", "#a3b92f"];

const arrow = (turn, color) => `<path d="M8 2l5.5 6H10v6H6V8H2.5z" fill="${color}" transform="rotate(${turn} 8 8)"/>`;
const light = (color) => `<circle cx="8" cy="8" r="5.5" fill="${color}"/>`;
const rimmed = (color) => `<rect x="1" y="1" width="14" height="14" rx="2" fill="${DARK}"/><circle cx="8" cy="8" r="5" fill="${color}"/>`;
const shape = (points, color) => `<polygon points="${points}" fill="${color}"/>`;
const mark = (path) => `<path d="${path}" fill="none" stroke="#fff" stroke-width="2" stroke-linecap="round"/>`;
const alone = (path, color) => `<path d="${path}" fill="none" stroke="${color}" stroke-width="2.5" stroke-linecap="round"/>`;
const [CROSS, BANG, TICK] = ["M5.5 5.5l5 5M10.5 5.5l-5 5", "M8 4.5v4M8 11.5v.01", "M5 8.3l2.2 2.2L11 6"];
const flag = (color) => `<path d="M4 2v12" stroke="${DARK}" stroke-width="1.5"/><path d="M5 2.5l8 3-8 3.5z" fill="${color}"/>`;
const quarters = (part) => `<circle cx="8" cy="8" r="5.5" fill="#fff" stroke="${DARK}"/>${part === 4 ? `<circle cx="8" cy="8" r="5.5" fill="${DARK}"/>`
  : part ? `<path d="M8 8V2.5A5.5 5.5 0 ${part > 2 ? 1 : 0} 1 ${["", "13.5 8", "8 13.5", "2.5 8"][part]}z" fill="${DARK}"/>` : ""}`;
const bars = (count, lit) => Array.from({ length: count }, (_, i) => `<rect x="${1 + (i * 14) / count}" y="${11 - (i * 9) / (count - 1 || 1)}" width="${14 / count - 1}" height="${3 + (i * 9) / (count - 1 || 1)}" fill="${i < lit ? BLUE : "#c9cdd1"}"/>`).join("");
const boxes = (lit) => [[1.5, 8.5], [8.5, 8.5], [1.5, 1.5], [8.5, 1.5]].map(([x, y], i) => `<rect x="${x}" y="${y}" width="6" height="6" fill="${i < lit ? BLUE : "#d5d9dd"}"/>`).join("");
const STAR = "M8 1.5l2 4.3 4.700.6-3.4 3.2.9 4.6L8 11.9l-4.2 2.3.9-4.6L1.3 6.4 6 5.800z";
const star = (part) => `<path d="${STAR}" fill="#fff" stroke="${YELLOW}"/>${part ? `<path d="${STAR}" fill="${YELLOW}"${part < 1 ? " style=\"clip-path: inset(0 50% 0 0)\"" : ""}/>` : ""}`;
const turns = (colors) => colors.map((color, i) => arrow(180 - (i * 180) / (colors.length - 1), color));

const SETS = {
  "3Arrows": turns([RED, YELLOW, GREEN]), "3ArrowsGray": turns([GREY, GREY, GREY]),
  "4Arrows": turns([RED, LEAN, CLIMB, GREEN]), "4ArrowsGray": turns([GREY, GREY, GREY, GREY]),
  "5Arrows": turns([RED, LEAN, YELLOW, CLIMB, GREEN]), "5ArrowsGray": turns([GREY, GREY, GREY, GREY, GREY]),
  "3TrafficLights1": [RED, YELLOW, GREEN].map(light), "3TrafficLights2": [RED, YELLOW, GREEN].map(rimmed), "4TrafficLights": [DARK, RED, YELLOW, GREEN].map(light),
  "4RedToBlack": [DARK, GREY, "#e79a94", RED].map(light),
  "3Signs": [shape("8,1.5 14.5,8 8,14.5 1.5,8", RED), shape("8,2 14.5,14 1.5,14", YELLOW), light(GREEN)],
  "3Symbols": [light(RED) + mark(CROSS), light(YELLOW) + mark(BANG), light(GREEN) + mark(TICK)],
  "3Symbols2": [alone("M4 4l8 8M12 4l-8 8", RED), alone("M8 3v6M8 13v.01", YELLOW), alone("M3 8.5l3.5 3.5L13 4.5", GREEN)],
  "3Flags": [RED, YELLOW, GREEN].map(flag), "3Stars": [0, 0.5, 1].map(star),
  "3Triangles": [shape("2,5 14,5 8,12", RED), shape("2,7 14,7 14,9.5 2,9.5", YELLOW), shape("2,11 14,11 8,4", GREEN)],
  "4Rating": [1, 2, 3, 4].map((lit) => bars(4, lit)), "5Rating": [0, 1, 2, 3, 4].map((lit) => bars(4, lit)),
  "5Quarters": [0, 1, 2, 3, 4].map(quarters), "5Boxes": [0, 1, 2, 3, 4].map(boxes),
};

/** The icon at a place of a set, or null for one there is none of. */
export function iconOf({ set, at }) {
  const drawn = SETS[set]?.[at];
  if (!drawn) return null;
  const icon = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  icon.setAttribute("viewBox", "0 0 16 16");
  icon.setAttribute("aria-hidden", "true");
  icon.classList.add("rule-icon");
  icon.innerHTML = drawn;
  return icon;
}
