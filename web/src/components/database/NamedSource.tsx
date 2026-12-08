import type { ReactNode } from "react";
import { useNamedSource } from "@/lib/pageNames";

/**
 * Draws a data source's name as the screen names it now (useNamedSource):
 * typed in another copy of it in this tab, it shows here at each key, only
 * this part drawn again — not the database's views around it.
 */
export function NamedSource<T extends { id: string; title: string; titleSpans?: unknown }>({ source, children }: {
  source: T;
  children: (named: T) => ReactNode;
}) {
  return <>{children(useNamedSource(source))}</>;
}
