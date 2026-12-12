import { createContext, useContext } from "react";

/**
 * Opens the "다중 출처 필터링" window of the dashboard filter whose condition
 * is open, from its "⋯"; null elsewhere.
 */
export const MultiSourceEditContext = createContext<(() => void) | null>(null);

export function useMultiSourceEdit() {
  return useContext(MultiSourceEditContext);
}
