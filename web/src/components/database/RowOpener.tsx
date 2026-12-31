import { type ButtonHTMLAttributes, forwardRef, type HTMLAttributes, type Ref } from "react";
import { usePagesOpen } from "@/lib/publicPageLinks";

/** What makes a row's card a button that opens it; a view link's rows open nowhere, and theirs are none (usePagesOpen). */
export function useRowCardPress(label: string): Pick<HTMLAttributes<HTMLElement>, "role" | "tabIndex" | "aria-label"> {
  return usePagesOpen() ? { role: "button", tabIndex: 0, "aria-label": label } : {};
}

/**
 * The button a row is opened by. Where rows open nowhere (usePagesOpen) it is
 * what it holds alone, in its look, and takes no press, key or focus; one
 * that holds only a mark (`mark`) keeps its name as a picture's.
 */
export const RowOpener = forwardRef<HTMLButtonElement, ButtonHTMLAttributes<HTMLButtonElement> & { mark?: boolean }>(
  function RowOpener({ mark = false, ...props }, ref) {
    const opens = usePagesOpen();
    if (opens) return <button type="button" {...props} ref={ref} />;
    const { onClick: _press, onAuxClick: _aux, onKeyDown: _key, "aria-label": label, ...rest } = props;
    return <div {...rest as HTMLAttributes<HTMLDivElement>} ref={ref as Ref<unknown> as Ref<HTMLDivElement>} data-row-opener="none"
      {...(mark ? { role: "img", "aria-label": label } : {})} />;
  },
);
