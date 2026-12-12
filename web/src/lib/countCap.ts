/**
 * A count over 99 reads "99+", so a count keeps its small place: the inbox's
 * unread, a large database's calculations, a data source's views ("99개 보기"
 * at 99 views, "99+개 보기" at 100), a view's group counts — a board's
 * columns and sub-groups, a table's, list's, gallery's and timeline's group
 * heads — and a map's rows with no place or a calendar's and timeline's with
 * no date ("위치 없음(99+개)", "날짜 없음(99+)"). A board's pinned
 * groups list theirs whole ("A 150").
 */
const COUNT_CAP = 99;

export function cappedCount(count: number): string {
  return count > COUNT_CAP ? `${COUNT_CAP}+` : String(count);
}

/**
 * A translation's options for a count it names: its plural the number's,
 * the number it shows capped (cappedCount) — i18next fills "{{count}}" from
 * `replace` while it picks the plural by `count`.
 */
export function cappedCountOptions(count: number): { count: number; replace?: { count: string } } {
  return count > COUNT_CAP ? { count, replace: { count: cappedCount(count) } } : { count };
}
