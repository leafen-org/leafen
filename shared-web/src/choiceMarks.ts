// The box or the ring the pointer is on, marked for its tint (choiceMarks.css).
// A style alone can't tell: the browser holds a mark pointed at when its words
// are, and the tint is the mark's own. A finger points at nothing.
import "./choiceMarks.css";

const marks = 'input[type="checkbox"], input[type="radio"]';

document.addEventListener("pointerover", (event) => {
  if (event.pointerType === "mouse" && event.target instanceof HTMLInputElement && event.target.matches(marks)) event.target.dataset.pointed = "";
}, { passive: true });
document.addEventListener("pointerout", (event) => {
  if (event.target instanceof HTMLInputElement) delete event.target.dataset.pointed;
}, { passive: true });
