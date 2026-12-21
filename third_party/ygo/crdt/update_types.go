package crdt

// UpdateTypesV1 counts the shared types a V1 update makes — each struct whose
// content is a type: a map, array, text or XML node — and how many of them
// are XML elements, the only nodes other nodes stand in. The structs are
// stepped over, not decoded, as UpdateStandsAloneV1 steps over them, so
// asking it of an update costs no more than reading its bytes once; a
// struct the update carries again is counted again. An update that doesn't
// read is an error. (Leafen fork: a canvas's room bounds how deep and large a
// peer's update can make its document by what the update makes, so the
// words typed into it, which make no type, are never tried on a copy.)
func UpdateTypesV1(update []byte) (types, elements int, err error) {
	f := v1Frame{buf: update}
	clients := f.uint()
	if f.err == nil && clients > maxV2Items {
		return 0, 0, ErrInvalidUpdate
	}
	var total uint64
	for group := uint64(0); group < clients && f.err == nil; group++ {
		structs := f.uint()
		if total += structs; total > maxV2Items {
			return 0, 0, ErrInvalidUpdate
		}
		f.uint() // client
		f.uint() // clock
		for each := uint64(0); each < structs && f.err == nil; each++ {
			info := f.byte()
			tag := info & 0x1f
			if tag == 0 || tag == 10 {
				f.uint() // a GC or skip struct's length
				continue
			}
			if info&flagHasOrigin != 0 {
				f.uint()
				f.uint()
			}
			if info&flagHasRightOrigin != 0 {
				f.uint()
				f.uint()
			}
			if info&(flagHasOrigin|flagHasRightOrigin) == 0 {
				if f.byte() == 1 {
					f.bytes()
				} else {
					f.uint()
					f.uint()
				}
				if info&flagHasParentSub != 0 {
					f.bytes()
				}
			}
			if tag != wireType {
				f.content(tag)
				continue
			}
			types++
			ref := f.byte()
			if ref == 3 {
				elements++
			}
			if typeRefHasName(ref) {
				f.bytes()
			}
		}
	}
	if f.err != nil {
		return 0, 0, f.err
	}
	return types, elements, nil
}
