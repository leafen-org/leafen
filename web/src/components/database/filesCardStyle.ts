import { createContext } from "react";
import type { PageLayoutFileStyle } from "@/lib/databasePageLayout";

/**
 * The style a page layout's card of a files property lays its files out in
 * (PropertyFilesGallery): there the value is tiles, elsewhere chips; the
 * builder's preview draws them only.
 */
export const FilesCardStyleContext = createContext<{ style: PageLayoutFileStyle; preview?: boolean } | null>(null);

/** A tile's width and height and the narrowest its column goes, as Notion's (seen 2026-12-06 at 1440 and at 411). */
export const FILE_TILE_SIZES: Record<PageLayoutFileStyle, { width: number; height: number; min: number }> = {
  landscape: { width: 170, height: 100, min: 150 },
  portrait: { width: 112, height: 150, min: 100 },
  square: { width: 130, height: 130, min: 130 },
};
