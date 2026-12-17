// What every part of an app's blocks reads: where they stand, whose names
// there are to choose, what its elements hold, and how a press is told to
// the app.
import { createContext, useContext } from "react";

import type { Choice } from "../PeoplePicker";
import type { Words } from "../words";
import type { Element, Group, Option, State } from "./model";

export type Kit = {
  t: Words;
  language: string;
  names: Record<string, string>;
  me: string;
  // The conversation of the message its blocks are in, when they are one's.
  channel?: string;
  people: Choice[];
  channels: Choice[];
  state: State;
  // Why a window's inputs can't be sent in, by block.
  errors?: Record<string, string>;
  // The element whose press its app is still being told.
  going?: string;
  hold: (block: string, element: Element, value: unknown) => void;
  run: (block: string, element: Element, more?: Record<string, unknown>) => void;
  load: (block: string, action: string, words: string) => Promise<{ options: Option[]; groups: Group[]; why?: string }>;
};

export const KitContext = createContext<Kit | null>(null);

export function useKit(): Kit {
  const kit = useContext(KitContext);
  if (!kit) throw new Error("blocks are drawn inside a KitContext");
  return kit;
}
