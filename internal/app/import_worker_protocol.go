package app

// importWorkerRequest / importWorkerResponse are the JSON protocol shared by
// the browser main module and the lazy import worker.
type importWorkerRequest struct {
	Mode  string        `json:"mode"`
	Name  string        `json:"name,omitempty"`
	Base  string        `json:"base,omitempty"`
	Data  []byte        `json:"data,omitempty"`
	Files []ImportInput `json:"files,omitempty"`
}

type importWorkerResponse struct {
	Project *Project      `json:"project,omitempty"`
	Report  *ImportReport `json:"report,omitempty"`
	Error   string        `json:"error,omitempty"`
}
