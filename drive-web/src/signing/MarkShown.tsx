// A signature as it is shown: its words as large as its place takes them, or
// its drawing.
import { useLayoutEffect, useRef, useState } from "react";
import type { Mark } from "./signatures";

/** Words on one line, as large as `share` of the place's height and no wider than the place. */
export function Words({ text, share = 0.62, size }: { text: string; share?: number; /** In pixels, where the words have a size of their own. */ size?: number }) {
  const box = useRef<HTMLSpanElement>(null);
  const [fit, setFit] = useState(0);
  useLayoutEffect(() => {
    const place = box.current?.parentElement;
    const words = box.current;
    if (!place || !words) return;
    const read = () => {
      const wanted = size ?? place.clientHeight * share;
      const shown = words.style.fontSize;
      words.style.fontSize = "100px";
      const wide = words.scrollWidth / 100;
      words.style.fontSize = shown;
      setFit(Math.min(wanted, (place.clientWidth * 0.96) / Math.max(wide, 0.01)));
    };
    read();
    const watch = new ResizeObserver(read);
    watch.observe(place);
    return () => watch.disconnect();
  }, [text, share, size]);
  return <span ref={box} className="signed-words" style={{ fontSize: fit || undefined }}>{text}</span>;
}

export function MarkShown({ mark }: { mark: Mark }) {
  if (!mark.strokes?.length) return <Words text={mark.text ?? ""} />;
  const height = 100;
  const width = height * (mark.aspect ?? 3);
  return (
    <svg className="signed-drawing" viewBox={`0 0 ${width} ${height}`} preserveAspectRatio="xMidYMid meet" aria-hidden>
      {mark.strokes.map((stroke, index) => (
        <path key={index} d={pathOf(stroke, width, height)} />
      ))}
    </svg>
  );
}

/** A pen's line through the middles between its spots, as the signed PDF draws it. */
export function pathOf(stroke: [number, number][], width: number, height: number): string {
  const spots = stroke.map(([x, y]) => [x * width, y * height]);
  if (!spots.length) return "";
  let path = `M${spots[0].map((each) => each.toFixed(1)).join(" ")}`;
  if (spots.length === 1) return `${path}l0.1 0`;
  for (let at = 1; at < spots.length; at++) {
    const [px, py] = spots[at - 1];
    const [x, y] = spots[at];
    const last = at === spots.length - 1;
    path += `Q${px.toFixed(1)} ${py.toFixed(1)} ${(last ? x : (px + x) / 2).toFixed(1)} ${(last ? y : (py + y) / 2).toFixed(1)}`;
  }
  return path;
}
