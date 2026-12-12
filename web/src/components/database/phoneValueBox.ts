import { keepPhoneCellBoxInSight } from "./phoneCellBoxInSight";

const BOX = "data-phone-value-box";

/**
 * On a phone a row page's text, number, link, email or phone value is
 * written in a box over its line, as a table's cell's value is: the box
 * stands where the line is, as wide as the value's place, the page left
 * where it rests, and rises 12 over the foot of what shows when the line is
 * under the keyboard (phoneCellBoxInSight.ts). The line keeps the height it
 * had at rest, read as the focus comes into it, while the box covers it and
 * the lines under it (DatabaseRowProperties.module.css). Called as the focus
 * comes into a line's value (`value`, its focused element `into`).
 */
export function openPhoneValueBox(value: HTMLElement, into: Element) {
  if (!value.closest('[data-phone="true"]') || into.parentElement !== value || !(into instanceof HTMLElement)) return;
  if (!into.matches('input:not([type="checkbox"]), [contenteditable="true"]')) return;
  if (!value.hasAttribute(BOX)) {
    value.style.setProperty("--row-value-rest", `${value.getBoundingClientRect().height}px`);
    value.setAttribute(BOX, "");
  }
  keepPhoneCellBoxInSight(value, into, () => {
    value.removeAttribute(BOX);
    value.style.removeProperty("--row-value-rest");
  });
}
