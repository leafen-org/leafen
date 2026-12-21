import { useLayoutEffect, useRef, useState, type RefObject } from "react";

/**
 * How many steps a head that is short of room has taken to keep in sight the
 * buttons it can't do without, close above all, and its file's name readable:
 * 0 everything with its words, and each step up to `steps` one thing less, as
 * the head says — a button's mark without its words (its words its label), or
 * the button gone where what it does is in the file's block menu too. Each
 * step is taken when the head can't show its buttons whole and given back once
 * the head is as wide as the step before needed, before the screen is drawn,
 * so nothing jumps (a phone's file head 390 wide put its close out of sight,
 * and a computer's window 600 wide beside the sidebar).
 */
export function useHeadRoom(head: RefObject<HTMLElement | null>, steps: number): number {
  const [step, setStep] = useState(0);
  const needed = useRef<number[]>([]);
  useLayoutEffect(() => {
    const box = head.current;
    if (!box) return undefined;
    const check = () => {
      if (step < steps && box.scrollWidth > box.clientWidth) {
        needed.current[step] = box.scrollWidth;
        setStep(step + 1);
      } else if (step > 0 && box.clientWidth >= needed.current[step - 1]) setStep(step - 1);
    };
    check();
    const observer = new ResizeObserver(check);
    observer.observe(box);
    return () => observer.disconnect();
  }, [head, step, steps]);
  return step;
}
