package app

// Protocol shared by the browser main WASM and the lazy AI worker.
const (
	aiWorkerOpSend        = "send"
	aiWorkerOpChoose      = "choose"
	aiWorkerOpApply       = "apply"
	aiWorkerOpApplyError  = "apply_error"
	aiWorkerOpPreflight   = "preflight"
	aiWorkerOpLayout      = "layout"
	aiWorkerOpSendLocal   = "send_local"
	aiWorkerOpChooseLocal = "choose_local"
)

type AIWorkerRequest struct {
	Op        string     `json:"op"`
	Project   *Project   `json:"project,omitempty"`
	Config    AIConfig   `json:"config,omitempty"`
	Meta      AIChatMeta `json:"meta,omitempty"`
	Text      string     `json:"text,omitempty"`
	Value     string     `json:"value,omitempty"`
	Source    string     `json:"source,omitempty"`
	Raw       string     `json:"raw,omitempty"`
	ErrorText string     `json:"errorText,omitempty"`
	ChipName  string     `json:"chipName,omitempty"`
	Prompt    string     `json:"prompt,omitempty"`
	LocalOnly bool       `json:"localOnly,omitempty"`
	AuthToken string     `json:"authToken,omitempty"`
}

type AIWorkerResponse struct {
	Result     AIChatResult    `json:"result,omitempty"`
	Project    *Project        `json:"project,omitempty"`
	Raw        string          `json:"raw,omitempty"`
	Preflight  bool            `json:"preflight,omitempty"`
	NetworkErr bool            `json:"networkErr,omitempty"`
	ErrorText  string          `json:"errorText,omitempty"`
	Error      string          `json:"error,omitempty"`
	Layout     *AILayoutResult `json:"layout,omitempty"`
}
