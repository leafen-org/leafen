package app

// childPageTakesLineTitle reports whether a block of this type turned into a
// page is titled by its words, as the change names them: a line of text, and
// an equation, whose words are its formula.
func childPageTakesLineTitle(blockType string) bool {
	_, words := graphTextBlockTypes[blockType]
	return words || blockType == graphBlockTypeEquation
}

// titleSpansWithout cuts from a line's spans the words typed to make it a
// page (its "/" command, `omitted`, the change's childPageTitleWithout), which
// the title the change gives leaves out: what is left keeps its formatting.
// Nil when no cut of them spells the title, as before the words were named.
func titleSpansWithout(spans []graphTextSpan, omitted any, title string) []graphTextSpan {
	words, _ := omitted.(string)
	spelled := spelledName(spans)
	if words == "" || len(spelled) != len(title)+len(words) {
		return nil
	}
	for at := len(title); at >= 0; at-- {
		if spelled[at:at+len(words)] != words || spelled[:at]+spelled[at+len(words):] != title {
			continue
		}
		kept, start := []graphTextSpan{}, 0
		for _, span := range spans {
			end := start + len(span.Text)
			if from, to := max(start, at), min(end, at+len(words)); from < to {
				span.Text = span.Text[:from-start] + span.Text[to-start:]
				if span.Text == "" {
					start = end
					continue
				}
			}
			kept, start = append(kept, span), end
		}
		return kept
	}
	return nil
}
