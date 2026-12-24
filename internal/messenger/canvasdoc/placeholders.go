package canvasdoc

import "regexp"

// Given is a canvas, a list or a file named in a line, by its ID: pressed, it
// opens. On a line of its own it is the card (File).
const Given = "given"

// Placeholder is a place kept for something to come — a person's card, a
// picture, a list (kind) — by a title, "" for its kind's own words: whoever
// writes in the canvas presses it and puts the thing there.
const Placeholder = "placeholder"

var placeholderWords = regexp.MustCompile(`^canvas_placeholder:(profile|workflow|canvas|image|file|link|video|audio|list)$`)
