import { InfoIcon, type GlyphFrame } from "@/icons/leafen";
import { outlinedFrame } from "@/icons/leafen/iconPrimitives";

// The "i" a described property's head ends in: its ring 12.25 across in a 16px high box as wide as the ring, in the
// box's middle, so it sits close to the name. [x, y, width, height] on a 20 box: the ring's ink as Phosphor draws it
// (its 104-unit outer radius about 128 of 256) and where it lands.
const DESCRIBED_MARK: GlyphFrame = outlinedFrame({ drawn: [1.875, 1.875, 16.25, 16.25], target: [0, 2.34375, 15.3125, 15.3125] });

/** A described property's "i" at a table head's name, a database's and a template preview's alike. */
export function HeadInfoMark() {
  return <InfoIcon size="small" trim frame={DESCRIBED_MARK} aria-hidden="true" />;
}
