// Package nameform is what the names people type a mark before may be made
// of — a channel's after "#", a user group's after "@", an emoji's between
// colons — as parts of a regular expression. Every script's letters count,
// those written with marks (Hindi's and Thai's vowels) and the letters that
// only follow others (Japanese "ー") too, or a name in them would be refused,
// or taken where it is made and not read where it is used.
package nameform

// Lower are the letters and digits of a name that has no capitals, inside a
// character class.
const Lower = `\p{Ll}\p{Lo}\p{Lm}\p{M}\p{N}`

// Emoji is an emoji's short name, without the colons around it.
const Emoji = `[` + Lower + `_+'-]+`
