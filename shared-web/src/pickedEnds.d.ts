export const squeezed: (words: unknown) => string;
export function pickNow(): { still: () => boolean; is: (other: unknown[]) => boolean };
export type PickedEnds = { from: { x: number; y: number }; to: { x: number; y: number }; words: string; first: Node; last: Node };
export function pickedEnds(root: Element): PickedEnds | null;
