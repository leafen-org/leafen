// What goes back to the thread a file was pressed in, for what it opens in
// the thread's place — a file's details — to offer ← in place of the thread,
// as Slack's does. None outside a thread.
import { createContext } from "react";

export const ThreadBack = createContext<(() => void) | undefined>(undefined);
