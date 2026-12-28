import type { GraphRowValue } from "@/contentGraph";

/** A value a timeline writes in a cell of this kind: given alone, or a cell's own whole value, its words keeping their formatting. */
export function writtenCell(type: GraphRowValue["type"], value: unknown): GraphRowValue {
  const cell = value as Partial<GraphRowValue> | null | undefined;
  return cell && typeof cell === "object" && cell.type === type && Array.isArray(cell.spans) ? cell as GraphRowValue : { type, value: value ?? null };
}
