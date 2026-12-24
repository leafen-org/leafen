package app

// rowNumbersKept adds to the properties a change may write the number of
// the ID properties its rows come with, when it is a Leafen file's restore:
// a row keeps the number the file carried, as it had it where the file was
// made. The restore's pages stay hidden until it ends, and the unique ID
// runner waits for them, so a database's next number follows the highest
// the file brought (database_unique_id_runner.go). Other changes leave the
// numbers to the server (database_unique_id_allocation.go).
func (hooks *contentGraphMutationHooks) rowNumbersKept(
	operations []graphOperation,
	runtimeWritable map[string]struct{},
) map[string]struct{} {
	if !hooks.FileRestore {
		return runtimeWritable
	}
	var kept map[string]struct{}
	for _, operation := range operations {
		if operation.Kind != graphOperationKindUpsertRow || operation.Row == nil {
			continue
		}
		for propertyID, value := range operation.Row.Values {
			if value.Type != graphValueTypeUniqueID {
				continue
			}
			if kept == nil {
				kept = make(map[string]struct{}, len(runtimeWritable)+1)
				for writable := range runtimeWritable {
					kept[writable] = struct{}{}
				}
			}
			kept[propertyID] = struct{}{}
		}
	}
	if kept == nil {
		return runtimeWritable
	}
	return kept
}

// movedRows are the rows the write moves into a database of the page, none
// but in a row's move.
func (hooks *contentGraphMutationHooks) movedRows() []string {
	if hooks.MovedRows == nil {
		return nil
	}
	return hooks.MovedRows()
}

// moveMade is what a row's move made in the database it goes into, nil for
// nothing and for any other write.
func (hooks *contentGraphMutationHooks) moveMade() *databaseRowPageMoveMade {
	if hooks.MoveMade == nil {
		return nil
	}
	if made := hooks.MoveMade(); !made.empty() {
		return made
	}
	return nil
}
