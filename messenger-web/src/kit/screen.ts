// This screen's own name among its person's: a window an app opens for a
// press shows on the screen it was pressed on.
import { createContext } from "react";

import { randomUUID } from "@leafen/shared-web/browserCrypto";

import type { Choice } from "../PeoplePicker";
import type { Words } from "../words";
import type { Offers } from "./useOffers";

export const SCREEN = randomUUID().slice(0, 12);

/** What apps' blocks read of the workspace, wherever they are drawn. */
export type KitPlace = {
  t: Words;
  language: string;
  names: Record<string, string>;
  me: string;
  people: Choice[];
  channels: Choice[];
  // The conversation on the screen, "" for none.
  channel: string;
  failed: (why: string) => void;
  // What the workspace's apps offer.
  offers: Offers;
};

export const KitPlaceContext = createContext<KitPlace | null>(null);
