/** Whether `there` comes true before the page was seen for `ms`, looked at after each `next`. */
export function seenWithin(ms: number, there: () => boolean | Promise<boolean>, next: () => Promise<unknown>): Promise<boolean>;
/** Till the next picture is drawn, or about as long where the page isn't seen. */
export function frame(): Promise<void>;
