// The kinds of charts, each drawn small: in the chart editor's list of them, and beside the one a chart is.
import type { ReactNode } from "react";

const bars = (heights: number[][], sideways = false): ReactNode => heights.map((parts, at) => {
  let from = 21;
  return parts.map((height, n) => {
    from -= height;
    const [x, y, w, h] = [3.5 + at * 6, from, 4, height];
    return <rect key={`${at}.${n}`} x={sideways ? 24 - y - h : x} y={sideways ? x : y} width={sideways ? h : w} height={sideways ? w : h} className={n ? "soft" : undefined} />;
  });
});
const floor = <path d="M2 21.5h20" className="line thin" />;
const wall = <path d="M2.5 2v20" className="line thin" />;
const slice = (from: number, to: number, r = 9, inner = 0) => {
  const at = (turn: number, by: number) => `${12 + by * Math.sin(turn * 2 * Math.PI)} ${12 - by * Math.cos(turn * 2 * Math.PI)}`;
  const large = to - from > 0.5 ? 1 : 0;
  return `M${at(from, r)}A${r} ${r} 0 ${large} 1 ${at(to, r)}L${inner ? `${at(to, inner)}A${inner} ${inner} 0 ${large} 0 ${at(from, inner)}` : "12 12"}Z`;
};
const dots = (at: number[][]) => at.map(([x, y, r = 1.4], n) => <circle key={n} cx={x} cy={y} r={r} className={n % 2 ? "soft" : undefined} />);

const marks: Record<string, ReactNode> = {
  line: <><path d="m3 17 6-6 5 4 7-9" className="line" /><path d="m3 9 6 6 5-1 7 4" className="line pale" />{floor}</>,
  smooth: <><path d="M3 17c4-12 7-2 10-4s4-7 8-7" className="line" /><path d="M3 9c4 0 5 7 9 6s5 3 9 3" className="line pale" />{floor}</>,
  markers: <><path d="m4 17 5-6 5 4 6-9" className="line" />{[[4, 17], [9, 11], [14, 15], [20, 6]].map(([x, y]) => <circle key={x} cx={x} cy={y} r="1.7" />)}{floor}</>,
  combo: <>{bars([[7], [11], [9]])}<path d="m4 9 7-5 8 3" className="line pale" />{floor}</>,
  area: <><path d="m3 21 0-6 6-6 6 4 6-7v15z" /><path d="m3 21 0-3 6-3 6 2 6-4v8z" className="soft" /></>,
  areaStacked: <><path d="m3 21 0-4 6-3 6 1 6-4v10z" /><path d="m3 17 0-6 6-4 6 2 6-5v7l-6 4-6-1z" className="soft" /></>,
  areaFull: <><path d="m3 21 0-8 6-3 6 2 6-4v13z" /><path d="M3 13V3h18v5l-6 4-6-2z" className="soft" /></>,
  column: <>{bars([[9], [15], [12]])}{floor}</>, columnStacked: <>{bars([[5, 4], [8, 7], [6, 4]])}{floor}</>, columnFull: <>{bars([[9, 8], [6, 11], [12, 5]])}{floor}</>,
  bar: <>{bars([[9], [15], [12]], true)}{wall}</>, barStacked: <>{bars([[5, 4], [8, 7], [6, 4]], true)}{wall}</>, barFull: <>{bars([[9, 8], [6, 11], [12, 5]], true)}{wall}</>,
  pie: <><path d={slice(0, 0.4)} /><path d={slice(0.4, 0.75)} className="soft" /><path d={slice(0.75, 1)} className="faint" /></>,
  doughnut: <><path d={slice(0, 0.4, 9, 4.5)} /><path d={slice(0.4, 0.75, 9, 4.5)} className="soft" /><path d={slice(0.75, 1, 9, 4.5)} className="faint" /></>,
  scatter: <>{dots([[6, 16], [8, 10], [11, 13], [13, 7], [16, 11], [18, 5], [19, 15]])}{floor}{wall}</>,
  bubble: <>{dots([[7, 15, 2.4], [12, 9, 3.4], [18, 14, 1.8], [18.5, 5.5, 2.2]])}{floor}{wall}</>,
  histogram: <><path d="M3 21v-5h4.5v-6H12V4h4.5v9H21v8z" />{floor}</>,
  box: <><path d="M7 3v18M17 5v15" className="line thin" /><rect x="4" y="8" width="6" height="8" /><rect x="14" y="10" width="6" height="6" className="soft" /></>,
  waterfall: <><rect x="3" y="14" width="4" height="7" /><rect x="8" y="9" width="4" height="5" /><rect x="13" y="6" width="4" height="3" /><rect x="18" y="6" width="3.5" height="15" className="soft" />{floor}</>,
  radar: <><path d="m12 3 8.5 6.2-3.2 10H6.7l-3.2-10z" className="line thin" /><path d="m12 6 5 4.5-2 6H9l-4-6z" className="soft" /></>,
  treemap: <><rect x="3" y="3" width="9" height="18" /><rect x="13" y="3" width="8" height="10" className="soft" /><rect x="13" y="14" width="8" height="7" className="faint" /></>,
  sunburst: <>
    <path d={slice(0, 0.55, 5)} /><path d={slice(0.55, 1, 5)} className="soft" /><path d={slice(0, 0.3, 9.5, 6)} />
    <path d={slice(0.3, 0.55, 9.5, 6)} className="faint" /><path d={slice(0.55, 0.85, 9.5, 6)} className="soft" /></>,
  funnel: <><rect x="3" y="4" width="18" height="4" /><rect x="6" y="10" width="12" height="4" className="soft" /><rect x="9" y="16" width="6" height="4" className="faint" /></>,
  stock: <><path d="M6 4v14M12 6v14M18 3v12" className="line thin" /><rect x="4.4" y="8" width="3.2" height="6" /><rect x="10.4" y="10" width="3.2" height="6" className="soft" /><rect x="16.4" y="5" width="3.2" height="7" />{floor}</>,
};

export const ChartMark = ({ kind, size }: { kind: string; size: number }) => <svg className="chart-mark" width={size} height={size} viewBox="0 0 24 24" aria-hidden>{marks[kind]}</svg>;
