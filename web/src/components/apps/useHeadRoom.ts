import { useLayoutEffect, useRef, useState, type RefObject } from "react";

/**
 * How much of a button a head that is short of room still shows, so the
 * buttons it can't do without — download, "페이지에 추가", close — stay in
 * sight: 0 the button with its words, 1 its mark alone (its words its label),
 * 2 none of it (what it does stays in the file's block menu). Each step is
 * taken when the head can't show its buttons whole and given back once the
 * head is as wide as the step before needed, before the screen is drawn, so
 * nothing jumps (a phone's file head 390 wide put its close out of sight).
 */
export function useHeadRoom(head: RefObject<HTMLElement | null>, active: boolean): 0 | 1 | 2 {
  const [step, setStep] = useState<0 | 1 | 2>(0);
  const needed = useRef<number[]>([]);
  useLayoutEffect(() => {
    const box = head.current;
    if (!box || !active) return undefined;
    const check = () => {
      if (step < 2 && box.scrollWidth > box.clientWidth) {
        needed.current[step] = box.scrollWidth;
        setStep((step + 1) as 1 | 2);
      } else if (step > 0 && box.clientWidth >= needed.current[step - 1]) setStep((step - 1) as 0 | 1);
    };
    check();
    const observer = new ResizeObserver(check);
    observer.observe(box);
    return () => observer.disconnect();
  }, [head, active, step]);
  return active ? step : 0;
}
