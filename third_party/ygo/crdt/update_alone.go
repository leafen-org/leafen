package crdt

// UpdateStandsAloneV1 reports whether a V1 update builds on nothing outside
// it: it carries each of its clients' structs from the first on, none
// missing, and whatever they follow, precede or stand in, as the encoding of
// a document's whole state does. All that holds of what such an update
// carries — the formatting of each of its strings — is then in its own
// bytes, and an update that doesn't stand alone may need the document it
// goes on. The structs are stepped over, not decoded, so asking it of a whole
// document is cheap beside decoding it. An update that doesn't read doesn't
// stand alone. (Leafen fork.)
func UpdateStandsAloneV1(update []byte) bool {
	frame := v1Frame{buf: update}
	clients := frame.uint()
	if frame.err != nil || clients > maxV2Items {
		return false
	}
	// For each client, where its structs end and how far others build on them.
	type reach struct{ end, needed uint64 }
	reaches := map[ClientID]*reach{}
	of := func(client ClientID) *reach {
		found := reaches[client]
		if found == nil {
			found = &reach{}
			reaches[client] = found
		}
		return found
	}
	var last *reach
	var lastClient ClientID
	for group := uint64(0); group < clients && frame.err == nil; group++ {
		structs := frame.uint()
		client, clock := ClientID(frame.uint()), frame.uint()
		if frame.err != nil || structs > maxV2Items || clock != 0 {
			return false
		}
		own := of(client)
		if own.end != 0 {
			return false // a later group in place of an earlier one
		}
		for each := uint64(0); each < structs && frame.err == nil; each++ {
			length, skipped, builtOn, count := frame.item()
			if skipped {
				return false
			}
			end, err := structEnd(clock, length)
			if err != nil {
				return false
			}
			for _, id := range builtOn[:count] {
				if id.Client == client && id.Clock < clock {
					continue
				}
				if last == nil || id.Client != lastClient {
					last, lastClient = of(id.Client), id.Client
				}
				last.needed = max(last.needed, id.Clock+1)
			}
			clock = end
		}
		own.end = clock
	}
	if frame.err != nil {
		return false
	}
	for _, each := range reaches {
		if each.needed > each.end {
			return false
		}
	}
	return true
}
