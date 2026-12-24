package canvasdoc

import "github.com/reearth/ygo/crdt"

// Rename puts one person in another's place wherever a canvas names them —
// a mention in its words, a person's card — within a transaction of its
// shared document, and says whether it named them at all.
func Rename(fragment *crdt.YXmlFragment, txn *crdt.Transaction, from, to string) bool {
	return renameIn(fragment.Children(), txn, from, to)
}

func renameIn[Child any](children []Child, txn *crdt.Transaction, from, to string) bool {
	renamed := false
	for _, child := range children {
		element, ok := any(child).(*crdt.YXmlElement)
		if !ok {
			continue
		}
		if element.NodeName == User || element.NodeName == UserCard {
			if user, _ := element.GetAttributeValue("user"); user == from {
				element.SetAttributeValue(txn, "user", to)
				renamed = true
			}
		}
		renamed = renameIn(element.Children(), txn, from, to) || renamed
	}
	return renamed
}
