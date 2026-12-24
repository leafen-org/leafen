package canvasdoc

import "slices"

// Files are the IDs of the files a canvas's blocks show: its pictures, its
// cards and its cover.
func Files(canvas Canvas) []string {
	found := []string{}
	if canvas.Cover != "" {
		found = append(found, canvas.Cover)
	}
	var gather func(blocks []Node)
	gather = func(blocks []Node) {
		for _, block := range blocks {
			if id := block.Attr("file"); id != "" {
				found = append(found, id)
			}
			gather(block.Content)
		}
	}
	gather(canvas.Blocks)
	return found
}

// Without is a canvas without the pictures, cards and cover of some files, by
// their IDs. What was left empty by it holds an empty line.
func Without(canvas Canvas, files []string) Canvas {
	if slices.Contains(files, canvas.Cover) {
		canvas.Cover = ""
	}
	var keep func(blocks []Node) []Node
	keep = func(blocks []Node) []Node {
		kept := make([]Node, 0, len(blocks))
		for _, block := range blocks {
			if id := block.Attr("file"); id != "" && slices.Contains(files, id) {
				continue
			}
			held := len(block.Content)
			block.Content = keep(block.Content)
			if held > 0 && len(block.Content) == 0 && block.Type != Paragraph && block.Type != Heading {
				block.Content = []Node{{Type: Paragraph}}
			}
			kept = append(kept, block)
		}
		return kept
	}
	canvas.Blocks = keep(canvas.Blocks)
	return canvas
}
