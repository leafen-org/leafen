"use client";

import { useSurfaceUndo, type SurfaceStep } from "@/lib/surfaceUndo";

/** A change made in "내 작업": what takes it back and what makes it again. */
export type MyTasksStep = SurfaceStep;

/**
 * "내 작업"'s own ⌘Z and ⌘⇧Z: a task checked off, renamed, given a date or
 * sent to the trash there comes back with ⌘Z. It is a screen with no editor
 * of its own (useSurfaceUndo).
 */
export const useMyTasksUndo: typeof useSurfaceUndo = useSurfaceUndo;
