import { followed } from "../../../shared-web/src/koreanParticles";

// A Korean particle after a value known only when the line is shown — a page
// title, a name, an address — is written in the copy as its pair, both forms
// ("{actor}을(를) 통해", "색상을 {color}(으)로 설정"); as the line is said, the one
// that fits the value's last sound is chosen, in one place (i18n/particlesThatFit.ts):
// "안내문 비서를 통해". A value in Latin letters keeps the pair. A name drawn by
// itself, outside its line's words, has its particle chosen here.

/** The subject marker after a name, both forms written. */
export const KOREAN_SUBJECT_PAIR = "이(가)";

/** The object marker after a name, both forms written. */
export const KOREAN_OBJECT_PAIR = "을(를)";

/**
 * What follows an update line's or a reaction head's actor in Korean
 * ({{subject}}; English says nothing there): a person's "님이", the "가" of one
 * with no name ("누군가가", "알 수 없는 사용자가"), the pair after a
 * connection's or an app's own name, or where that name is drawn by itself
 * (`drawn`) the one that fits it. The reader's own lines say "내가" in
 * their words and take none.
 */
export function koreanActorSubject(actor: "person" | "unnamed" | "service" | "reader", drawn = "") {
  return actor === "person" ? "님이" : actor === "unnamed" ? "가" : actor === "service" ? followed(KOREAN_SUBJECT_PAIR, drawn) : "";
}
