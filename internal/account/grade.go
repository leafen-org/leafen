package account

// Grade is what a connection's key may do, by the grades the documents hold
// keys to. Each holds those before it.
type Grade string

const (
	// GradeRead only reads: the server refuses its changes before a
	// service's handler (app.Service's Changes says which of a service's
	// requests those are), so a handler asks it only of a request that reads
	// and hands out a way to change — an address or a token that writes.
	GradeRead Grade = "read"
	// GradeContent changes content.
	GradeContent Grade = "content"
	// GradeStructure changes how things are arranged as well.
	GradeStructure Grade = "structure"
	// GradeAdmin does whatever its person may.
	GradeAdmin Grade = "admin"
)
