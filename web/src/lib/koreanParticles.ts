// A Korean particle after a value known only when the line is shown — a page
// title, a name, an address — stays the pair the copy writes, as Korean
// writes a particle after a value it can't see ("{actor}을(를) 통해",
// "색상을 {color}(으)로 설정", "색상을 기본값(으)로 설정"); a form is fixed only
// where the words before it are, or where a line fixes one itself (the
// question before a language change — the copy check's PARTICLE_AS_NOTION).
// Nothing picks a form from the value's last sound.

/** The subject marker after a name, both forms written. */
export const KOREAN_SUBJECT_PAIR = "이(가)";

/** The object marker after a name, both forms written. */
export const KOREAN_OBJECT_PAIR = "을(를)";

/**
 * What follows an update line's or a reaction head's actor in Korean
 * ({{subject}}; English says nothing there): a person's "님이", the "가" of one
 * with no name ("누군가가", "알 수 없는 사용자가"), the pair after a
 * connection's or an app's own name. The reader's own lines say "내가" in
 * their words and take none.
 */
export function koreanActorSubject(actor: "person" | "unnamed" | "service" | "reader") {
  return actor === "person" ? "님이" : actor === "unnamed" ? "가" : actor === "service" ? KOREAN_SUBJECT_PAIR : "";
}
