import { createContext } from "react";
import type { DbProperty, Page } from "@/lib/types";
import type { PropertyCellEnvironment } from "./propertyCellTypes";

export type CardValueBox = { left: number; top: number; width: number; height: number };

/** A card's or a list row's value being edited: where it was pressed, and what follows its closing — by Enter or Escape, or by a press. */
export type CardValueOpening = {
  press: "editor" | "formula" | "rollup";
  box: CardValueBox;
  property: DbProperty;
  page: Page;
  environment: PropertyCellEnvironment;
  closed(byKey: boolean): void;
};

/** Opens a value's editor over its view; null outside a view of a database's cards or rows. */
export const CardValueEditorContext = createContext<((opening: CardValueOpening) => void) | null>(null);
