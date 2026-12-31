import { createContext } from "react";
import type { PageLayoutFileStyle } from "@/lib/databasePageLayout";

/**
 * The style a page layout's card of a files property lays its files out in
 * (PropertyFilesGallery): there the value is tiles, elsewhere chips; the
 * builder's preview draws them only.
 */
export const FilesCardStyleContext = createContext<{ style: PageLayoutFileStyle; preview?: boolean } | null>(null);

/**
 * A line of pinned values — a page's under its title, a wiki's bar — where a
 * files value is up to three squares and a count (PinnedFiles); the builder's
 * preview draws them only.
 */
export const FilesLineContext = createContext<"line" | "preview" | null>(null);

/** A tile's width and height and the narrowest its column goes. */
export const FILE_TILE_SIZES: Record<PageLayoutFileStyle, { width: number; height: number; min: number }> = {
  landscape: { width: 170, height: 100, min: 150 },
  portrait: { width: 112, height: 150, min: 100 },
  square: { width: 130, height: 130, min: 130 },
};
