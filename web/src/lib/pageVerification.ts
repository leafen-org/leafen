import type { Page } from "./types";

type Verification = Pick<Page, "verifiedAt" | "verificationExpiresAt">;

export function isPageVerified(page?: Verification | null, now = Date.now()) {
  if (!page?.verifiedAt) return false;
  if (!page.verificationExpiresAt) return true;
  const expiresAt = new Date(page.verificationExpiresAt).getTime();
  return Number.isNaN(expiresAt) || expiresAt > now;
}

/**
 * Whether the page's verification ran out: the page keeps who gave it and
 * until when, and its own bar says so. Everywhere else it is a page not
 * verified (isPageVerified).
 */
export function isPageVerificationExpired(page?: Verification | null, now = Date.now()) {
  return Boolean(page?.verifiedAt) && !isPageVerified(page, now);
}
