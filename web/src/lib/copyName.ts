/**
 * A copy's name, for a duplicated view and a builder's duplicated tab:
 * "〈name〉 (1)", a name already ending in "(n)" going on to "(n+1)",
 * whatever names stand beside it — copied again and again, a view gives
 * "〈name〉 (1)" each time (대상 → 대상 (1), again → 대상 (1), 대상 (1) →
 * 대상 (2)).
 */
export function copyName(name: string): string {
  const numbered = /^(.*) \((\d+)\)$/u.exec(name);
  return numbered ? `${numbered[1]} (${Number(numbered[2]) + 1})` : `${name} (1)`;
}
