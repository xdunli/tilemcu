package app

import "tilemcu/internal/protocol"

// Historical package-level names remain as aliases to internal/protocol so
// existing generators, workers and tests compile unchanged.
type (
	ImportReport               = protocol.ImportReport
	ImportInput                = protocol.ImportInput
	GeneratedFile              = protocol.GeneratedFile
	ideProjectSettingsSnapshot = protocol.ProjectSettingsSnapshot
	ideProjectSnapshot         = protocol.ProjectSnapshot
	ideLayoutSnapshot          = protocol.LayoutSnapshot
	ideChipSnapshot            = protocol.ChipSnapshot
	ideWriterJob               = protocol.WriterJob
	ideWriterRequest           = protocol.WriterRequest
	ideWriterResponse          = protocol.WriterResponse
	ideWriterCapture           = protocol.WriterCapture
)
