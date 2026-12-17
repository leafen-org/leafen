package canvasdoc

// Mention is a person (or a bot) named in a canvas's words: who, the
// section that names them, and that section's line of words.
type Mention struct {
	User    string
	Section string
	Line    string
}

// Mentions are those a canvas's blocks name, each once a section, in the
// order they stand.
func Mentions(blocks []Node) []Mention {
	found := []Mention{}
	seen := map[[2]string]bool{}
	var gather func(blocks []Node, section string)
	gather = func(blocks []Node, section string) {
		for _, block := range blocks {
			here := section
			if id := block.Attr("id"); id != "" && sectionBlocks[block.Type] {
				here = id
			}
			for _, part := range block.Content {
				if user := part.Attr("user"); part.Type == User && user != "" && here != "" && !seen[[2]string{user, here}] {
					seen[[2]string{user, here}] = true
					found = append(found, Mention{User: user, Section: here, Line: Words([]Node{block})})
				}
			}
			gather(block.Content, here)
		}
	}
	gather(blocks, "")
	return found
}
