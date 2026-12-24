import type { ReactNode } from "react";
import { appReadsFromRight } from "@/lib/textDirection";

/**
 * A person's words within a box of the app's that is read from the right, in their own order — an English name keeps its full
 * stop at its end —, the box's line lying the box's way. In an app read from the left they are the box's own words, as they were.
 */
export function ReadOwnWay({ children }: { children: ReactNode }) {
  return appReadsFromRight() ? <bdi>{children}</bdi> : children;
}
