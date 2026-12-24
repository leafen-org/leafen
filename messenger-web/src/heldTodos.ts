// The reader's to-dos as the messenger holds them (useTodos.ts), for what is
// drawn apart from its screens: a day in a canvas shows the reminder on it
// and sets one.
import { useSyncExternalStore } from "react";

import type { Todo } from "./useTodos";

/** A day in a canvas: the canvas, the day's own mark there, and what its line says. */
export type CanvasDay = { file: string; record: string; title: string };

export type HeldTodos = {
  todos: Todo[];
  remindDay: (day: CanvasDay, due: Date) => Promise<void>;
  complete: (id: string, done?: boolean) => Promise<boolean>;
  remove: (id: string) => Promise<boolean>;
};

let held: HeldTodos | null = null;
const heard = new Set<() => void>();

export function holdTodos(now: HeldTodos) {
  held = now;
  for (const hear of heard) hear();
}

export const useHeldTodos = () => useSyncExternalStore((hear) => (heard.add(hear), () => void heard.delete(hear)), () => held);
