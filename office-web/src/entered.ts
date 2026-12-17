// An Enter that is the person's: one pressed while letters are being put
// together (Korean, Japanese, Chinese) only settles them, and the browser
// sends the Enter itself after it. Every field that acts on Enter asks here.
import type { KeyboardEvent } from "react";

export const entered = (event: KeyboardEvent): boolean => event.key === "Enter" && !event.nativeEvent.isComposing && event.nativeEvent.keyCode !== 229;
