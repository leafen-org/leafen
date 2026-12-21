// A small picture of a spreadsheet's chart, as Import chart shows each to
// choose from: its kind drawn with its series' values in the Office theme's
// colours, its title over it and its series (a pie's slices) named under it.
import type { ReactNode } from "react";
import type { SheetChart } from "./sheetCharts";

const [width, height] = [300, 185];
const plot = { left: 34, top: 30, right: 292, bottom: 150 };

export function ChartPicture({ chart }: { chart: SheetChart }) {
  const colours = chart.colours.map((colour) => `#${colour}`);
  const values = chart.series.flatMap(({ values: all }) => all.map((value) => value ?? 0));
  const stacked = chart.kind === "columnStacked" || chart.kind === "barStacked";
  const sums = chart.categories.map((_, at) => chart.series.reduce((sum, { values: all }) => sum + Math.max(0, all[at] ?? 0), 0));
  // Counted a value at a time: a chart over a long column has more values than a call takes arguments.
  const top = (stacked ? sums : values).reduce((most, value) => Math.max(most, value), 1);
  const least = values.reduce((low, value) => Math.min(low, value), 0);
  const across = plot.right - plot.left, down = plot.bottom - plot.top;
  const y = (value: number) => plot.bottom - ((value - least) / (top - least)) * down;
  const x = (value: number) => plot.left + ((value - least) / (top - least)) * across;
  const count = Math.max(1, chart.categories.length);
  const band = (chart.kind === "bar" || chart.kind === "barStacked" ? down : across) / count;
  const shapes: ReactNode[] = [];
  if (chart.kind === "pie" || chart.kind === "doughnut") {
    const first = chart.series[0]?.values.map((value) => Math.max(0, value ?? 0)) ?? [];
    const total = first.reduce((sum, value) => sum + value, 0) || 1;
    let turned = -Math.PI / 2;
    first.forEach((value, at) => {
      const end = turned + (value / total) * Math.PI * 2;
      const [cx, cy, r] = [width / 2, 92, 58];
      const point = (angle: number) => `${cx + r * Math.cos(angle)} ${cy + r * Math.sin(angle)}`;
      shapes.push(<path key={at} d={`M${cx} ${cy}L${point(turned)}A${r} ${r} 0 ${end - turned > Math.PI ? 1 : 0} 1 ${point(end)}Z`} fill={colours[at % colours.length]} />);
      turned = end;
    });
    if (chart.kind === "doughnut") shapes.push(<circle key="hole" className="chart-picture-ground" cx={width / 2} cy={92} r={29} />);
  } else if (chart.kind === "line" || chart.kind === "area" || chart.kind === "scatter") {
    chart.series.forEach(({ values: all }, n) => {
      const points = all.map((value, at) => [plot.left + band * (at + 0.5), y(value ?? 0)]);
      const colour = colours[n % colours.length];
      if (chart.kind === "scatter") points.forEach(([px, py], at) => shapes.push(<circle key={`${n}.${at}`} cx={px} cy={py} r={3} fill={colour} />));
      else {
        const line = points.map(([px, py]) => `${px} ${py}`).join("L");
        shapes.push(chart.kind === "area"
          ? <path key={n} d={`M${points[0]?.[0] ?? 0} ${y(0)}L${line}L${points.at(-1)?.[0] ?? 0} ${y(0)}Z`} fill={colour} opacity={0.8} />
          : <path key={n} d={`M${line}`} fill="none" stroke={colour} strokeWidth={2} />);
      }
    });
  } else {
    const sideways = chart.kind === "bar" || chart.kind === "barStacked";
    const wide = (band * 0.7) / (stacked ? 1 : chart.series.length);
    chart.categories.forEach((_, at) => {
      let base = 0;
      chart.series.forEach(({ values: all }, n) => {
        const value = all[at] ?? 0;
        const from = stacked ? base : 0;
        base += stacked ? Math.max(0, value) : 0;
        const slot = band * at + band * 0.15 + (stacked ? 0 : wide * n);
        const colour = colours[n % colours.length];
        shapes.push(sideways
          ? <rect key={`${n}.${at}`} x={Math.min(x(from), x(from + value))} y={plot.top + slot} width={Math.abs(x(from + value) - x(from))} height={wide} fill={colour} />
          : <rect key={`${n}.${at}`} x={plot.left + slot} y={Math.min(y(from), y(from + value))} width={wide} height={Math.abs(y(from + value) - y(from))} fill={colour} />);
      });
    });
  }
  const round = chart.kind === "pie" || chart.kind === "doughnut";
  return (
    <svg width={width} height={height} viewBox={`0 0 ${width} ${height}`} aria-hidden>
      <rect className="chart-picture-ground" width={width} height={height} />
      <text className="chart-picture-title" x={10} y={18} fontSize={14}>{chart.title}</text>
      {!round && [0, 0.5, 1].map((part) => <line key={part} className="chart-picture-grid" x1={plot.left} x2={plot.right} y1={plot.top + down * part} y2={plot.top + down * part} />)}
      {shapes}
      {(round ? chart.categories : chart.series.map(({ name }) => name)).slice(0, 4).map((name, n) => (
        <g key={n} transform={`translate(${12 + n * 72} 172)`}>
          <rect width={8} height={8} y={-7} fill={colours[n % colours.length]} />
          <text className="chart-picture-words" x={12} fontSize={10}>{name.slice(0, 10)}</text>
        </g>
      ))}
    </svg>
  );
}
