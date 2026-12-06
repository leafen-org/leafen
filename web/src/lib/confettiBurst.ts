// The pieces' start values and their motion and shape each frame (confettiBurst
// and drawPiece below) are adapted from canvas-confetti 1.9.4
// (https://github.com/catdad/canvas-confetti, src/confetti.js: randomPhysics
// and updateFetti), under its ISC License:
//
// Copyright (c) 2020, Kiril Vatev
//
// Permission to use, copy, modify, and/or distribute this software for any
// purpose with or without fee is hereby granted, provided that the above
// copyright notice and this permission notice appear in all copies.
//
// THE SOFTWARE IS PROVIDED "AS IS" AND THE AUTHOR DISCLAIMS ALL WARRANTIES
// WITH REGARD TO THIS SOFTWARE INCLUDING ALL IMPLIED WARRANTIES OF
// MERCHANTABILITY AND FITNESS. IN NO EVENT SHALL THE AUTHOR BE LIABLE FOR
// ANY SPECIAL, DIRECT, INDIRECT, OR CONSEQUENTIAL DAMAGES OR ANY DAMAGES
// WHATSOEVER RESULTING FROM LOSS OF USE, DATA OR PROFITS, WHETHER IN AN
// ACTION OF CONTRACT, NEGLIGENCE OR OTHER TORTIOUS ACTION, ARISING OUT OF
// OR IN CONNECTION WITH THE USE OR PERFORMANCE OF THIS SOFTWARE.
//
// The third-party notices list it too (web/notices/THIRD-PARTY-NOTICES.txt).

// A button's "효과 클릭 › 컨페티", as Notion's (seen 2026-12-06 in Chrome at
// 1440, dark, dpr 1, in two tabs): pressed, small pieces of blue, amber,
// yellow and red paper burst from the button up and to both sides at once,
// slow, fall and fade, gone in under two seconds. They are drawn on one
// canvas over the whole window that takes no press (fixed, pointer-events
// none, z-index 100, Notion's), so the page under it keeps working, and it
// goes when the last piece has faded. A second press while pieces still fly adds its own to the
// same canvas. Nothing is drawn where the reader asked for less motion.
//
// The pieces move as the well-known canvas-confetti library moves them, which
// Notion's canvas is drawn by: each starts at a random speed in a direction
// of the upper half, loses a tenth of its speed a frame, falls by gravity,
// wobbles and tilts as paper does, a square or a round one, and fades as its
// time runs out.

type Piece = {
  x: number; y: number; angle: number; velocity: number; wobble: number; wobbleSpeed: number;
  tilt: number; tick: number; color: string; round: boolean;
};

const COLORS = ["#0c7bdc", "#f2a516", "#ffc94d", "#e3442f"];
// How many pieces a press throws, how fast they start (px a frame), how fast
// they slow, fall and fade, and how large they are, after Notion's burst
// (about 55 pieces, first above the button and 200px across, then falling
// about 300px across; the canvas gone by 1.7s).
const PIECES = 60, SPEED = 12, DECAY = 0.9, GRAVITY = 3, TICKS = 100, SCALE = 0.45;

let canvas: HTMLCanvasElement | null = null;
let pieces: Piece[] = [];
let frame = 0;

function reducedMotion() {
  return typeof window.matchMedia === "function" && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
}

/** Throws a burst of paper from a point of the window, as a button with the confetti click effect does when pressed. */
export function confettiBurst(origin: { x: number; y: number }) {
  if (typeof document === "undefined" || reducedMotion()) return;
  for (let index = 0; index < PIECES; index++) {
    pieces.push({
      x: origin.x, y: origin.y, angle: -Math.random() * Math.PI,
      velocity: SPEED * 0.5 + Math.random() * SPEED, wobble: Math.random() * 10,
      wobbleSpeed: Math.min(0.11, Math.random() * 0.1 + 0.05), tilt: (Math.random() * 0.5 + 0.25) * Math.PI,
      tick: 0, color: COLORS[index % COLORS.length]!, round: Math.random() < 0.5,
    });
  }
  if (!canvas) {
    canvas = document.createElement("canvas");
    canvas.setAttribute("aria-hidden", "true");
    canvas.dataset.confetti = "";
    Object.assign(canvas.style, { position: "fixed", inset: "0px", width: "100%", height: "100%", pointerEvents: "none", zIndex: "100" });
    document.body.appendChild(canvas);
  }
  if (!frame) frame = requestAnimationFrame(draw);
}

function draw() {
  const target = canvas;
  if (!target) { frame = 0; return; }
  const ratio = window.devicePixelRatio || 1, width = window.innerWidth, height = window.innerHeight;
  if (target.width !== Math.round(width * ratio) || target.height !== Math.round(height * ratio)) {
    target.width = Math.round(width * ratio);
    target.height = Math.round(height * ratio);
  }
  const context = target.getContext("2d");
  if (!context) { finish(); return; }
  context.setTransform(ratio, 0, 0, ratio, 0, 0);
  context.clearRect(0, 0, width, height);
  pieces = pieces.filter((piece) => piece.tick < TICKS);
  for (const piece of pieces) drawPiece(context, piece);
  if (pieces.length) frame = requestAnimationFrame(draw);
  else finish();
}

function drawPiece(context: CanvasRenderingContext2D, piece: Piece) {
  piece.x += Math.cos(piece.angle) * piece.velocity;
  piece.y += Math.sin(piece.angle) * piece.velocity + GRAVITY;
  piece.velocity *= DECAY;
  piece.wobble += piece.wobbleSpeed;
  piece.tilt += 0.1;
  const wobbleX = piece.x + 10 * SCALE * Math.cos(piece.wobble), wobbleY = piece.y + 10 * SCALE * Math.sin(piece.wobble);
  const spin = Math.random() + 2, tiltSin = Math.sin(piece.tilt), tiltCos = Math.cos(piece.tilt);
  const x1 = piece.x + spin * tiltCos, y1 = piece.y + spin * tiltSin;
  const x2 = wobbleX + spin * tiltCos, y2 = wobbleY + spin * tiltSin;
  context.globalAlpha = Math.max(0, 1 - piece.tick++ / TICKS);
  context.fillStyle = piece.color;
  context.beginPath();
  if (piece.round) {
    context.ellipse(piece.x, piece.y, Math.abs(x2 - x1) * 0.6, Math.abs(y2 - y1) * 0.6, (Math.PI / 10) * piece.wobble, 0, 2 * Math.PI);
  } else {
    context.moveTo(piece.x, piece.y);
    context.lineTo(wobbleX, y1);
    context.lineTo(x2, y2);
    context.lineTo(x1, wobbleY);
  }
  context.closePath();
  context.fill();
}

function finish() {
  canvas?.remove();
  canvas = null;
  pieces = [];
  frame = 0;
}
