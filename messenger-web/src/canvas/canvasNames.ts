// Who and what a canvas's parts name, and what pressing one opens: read
// through one context, so a name changed shows at once.
import { createContext, useContext, type ReactNode } from "react";

import type { Words } from "../words";

export type CanvasNames = {
  // The canvas they are in, none for one only shown (a template before it is used).
  id?: string;
  // Whether the reader may comment and react there, not only look.
  says?: boolean;
  t: Words;
  language: string;
  names: Record<string, string>;
  // Who reads it, its link, and the workspace everyone with it is of.
  me?: string;
  link?: string;
  workspace?: string;
  // The channels there are, to share what stands in it with.
  channels?: { id: string; name: string }[];
  channelName: (id: string) => string | undefined;
  openPerson: (id: string) => void;
  openChannel: (id: string, ts?: string) => void;
  openCanvas: (id: string) => void;
  // A list's table, drawn where it stands in a canvas; onTitle hears its name as it is now, onGone that it was deleted.
  drawList?: (id: string, onTitle: (title: string) => void, onGone: () => void) => ReactNode;
};
export const CanvasContext = createContext<CanvasNames | null>(null);
export const useNames = () => useContext(CanvasContext)!;
