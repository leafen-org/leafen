package crdt

// The kinds RootKinds tells of.
const (
	RootMap   = "map"
	RootArray = "array"
	RootText  = "text"
	RootXML   = "xml"
)

// RootKinds are the document's root types that have something in them, by their
// names, each with its kind: the one it was asked for as (GetMap and the
// others), or, where nothing asked for it yet, the one what is in it tells — an
// update names a root type and doesn't say what it is. An array of texts alone
// is told from a text by how each came: a text's are runs of letters.
//
// Must not be called from inside a Transact callback.
func (d *Doc) RootKinds() map[string]string {
	d.mu.RLock()
	defer d.mu.RUnlock()
	kinds := map[string]string{}
	for name, root := range d.share {
		if kind := rootKind(root); kind != "" {
			kinds[name] = kind
		}
	}
	return kinds
}

func rootKind(root sharedType) string {
	at := root.baseType()
	switch root.(type) {
	case *YMap:
		return RootMap
	case *YArray:
		return RootArray
	case *YText:
		return RootText
	case *YXmlFragment:
		return RootXML
	}
	for item := at.start; item != nil; item = item.Right {
		// A map's entries are on the list too, each with its key.
		if item.Deleted || item.ParentSub != nil {
			continue
		}
		switch content := item.Content.(type) {
		case *ContentString, *ContentFormat, *ContentEmbed:
			return RootText
		case *ContentType:
			switch content.Type.owner.(type) {
			case *YXmlElement, *YXmlText, *YXmlFragment:
				return RootXML
			}
		}
		return RootArray
	}
	for _, item := range at.itemMap {
		if item != nil && !item.Deleted {
			return RootMap
		}
	}
	return ""
}
