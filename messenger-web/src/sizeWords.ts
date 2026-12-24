import { formatNumber } from "./words";

/** How large a file is, as the screens say it: 12kB, 3.4MB. */
export const sizeWords = (bytes: number) =>
  bytes >= 1e6
    ? `${formatNumber(bytes / 1e6, { minimumFractionDigits: 1, maximumFractionDigits: 1 })}MB`
    : `${formatNumber(Math.max(1, Math.round(bytes / 1e3)))}kB`;
