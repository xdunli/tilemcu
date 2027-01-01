package protocol

// ImportReport summarizes a messy-project import.
type ImportReport struct {
	Folder         string
	Mode           string
	Chip           string
	FilesKept      int
	Functions      int
	Routines       int
	PatternBlocks  int
	FallbackBlocks int
	Modules        []string
	Notes          []string
	DetectedMain   string
}

// ImportInput is one in-memory file picked from a folder (used by the
// browser build where no local filesystem path exists).
type ImportInput struct {
	Path string
	Data []byte
}

// GeneratedFile is one generated source/output file shared by the codegen
// pipeline and the worker protocols.
type GeneratedFile struct {
	Path    string
	Content string
}
