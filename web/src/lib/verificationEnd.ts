/**
 * When a verification chosen now ends, the one rule every place that
 * verifies follows — a page's "인증 추가" and its "인증됨" menu's "만료일", a
 * Verification cell, and an agent's days and day on the server
 * (mcpVerificationEnd): as the day chosen begins where the reader is ("30일
 * 동안" chosen on November 30 is "…2026년 12월 30일 오전 12:00까지 인증", and so
 * are 90 and 7 days and a day picked; its cell "12월 30일까지 인증 유효").
 */
export function verificationEnd(day: Date | string): Date {
  if (day instanceof Date) return new Date(day.getFullYear(), day.getMonth(), day.getDate());
  const [year, month, date] = day.split("-").map(Number);
  return new Date(year, month - 1, date);
}

/** The end of a verification for so many days from today (verificationEnd). */
export function verificationEndIn(days: number, now = new Date()): Date {
  return new Date(now.getFullYear(), now.getMonth(), now.getDate() + days);
}

/**
 * How many of the reader's days a verification runs, from the day it began
 * to the day it ends: 7 for "7일 동안", whether it ends as that day begins or,
 * as one made before, as it ends.
 */
export function verificationDays(start: string, end: string): number {
  const dayOf = (value: string) => {
    const at = new Date(value);
    return Date.UTC(at.getFullYear(), at.getMonth(), at.getDate());
  };
  return Math.round((dayOf(end) - dayOf(start)) / 86_400_000);
}
