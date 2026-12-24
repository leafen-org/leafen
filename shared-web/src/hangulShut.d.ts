/** What a file says keeps it shut: a password; its being saved for distribution, an HWPX, which no password opens; "" for one that is open. */
export function hangulShut(bytes: Uint8Array): Promise<"password" | "distribution" | "">;
/** What whoever made a file holds back of it besides its being changed. */
export type HangulHeld = { copying: boolean; printing: boolean };
/** What whoever made a file holds back of it, saving it for distribution: null for a file that holds nothing back. */
export function hangulHeld(bytes: Uint8Array): HangulHeld | null;
