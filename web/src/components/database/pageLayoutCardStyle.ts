import { createContext } from "react";
import type { PageLayoutCardStyle, PageLayoutFileStyle, PageLayoutNumberStyle } from "@/lib/databasePageLayout";

/**
 * The styles a property's own card takes, as the layout builder's card
 * setting "스타일" offers them (Notion's, seen 2026-12-06): a files value's
 * tiles and a number's size. A card keeps its style across a type change, so
 * one of the other kind reads as the type's default.
 */
export const FILE_CARD_STYLES: readonly PageLayoutFileStyle[] = ["landscape", "portrait", "square"];
export const NUMBER_CARD_STYLES: readonly PageLayoutNumberStyle[] = ["large", "small"];

export function fileCardStyle(style: PageLayoutCardStyle | undefined): PageLayoutFileStyle {
  return FILE_CARD_STYLES.find((choice) => choice === style) ?? "landscape";
}

export function numberCardStyle(style: PageLayoutCardStyle | undefined): PageLayoutNumberStyle {
  return style === "small" ? "small" : "large";
}

/** The style of the layout card a number is drawn in, on the page and in the builder: a large one's ring is thicker (NumberValueDisplay). */
export const NumberCardStyleContext = createContext<PageLayoutNumberStyle | null>(null);
