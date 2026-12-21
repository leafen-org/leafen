/** Whether a message is of emoji alone, 1 to 23 of them (Slack's jumbo emoji). */
export function jumboText(text: string): boolean {
  const codes = text.match(/:[a-z0-9_+'-]+(?:::skin-tone-[2-6])?:/g) ?? [];
  const rest = text.replace(/:[a-z0-9_+'-]+(?:::skin-tone-[2-6])?:/g, "");
  const faces = rest.match(/\p{Extended_Pictographic}(\u{FE0F}|\u{200D}\p{Extended_Pictographic}|[\u{1F3FB}-\u{1F3FF}])*/gu) ?? [];
  const left = rest.replace(/\p{Extended_Pictographic}|\u{FE0F}|\u{200D}|[\u{1F3FB}-\u{1F3FF}]|\s/gu, "");
  const count = codes.length + faces.length;
  return left === "" && count >= 1 && count <= 23;
}
