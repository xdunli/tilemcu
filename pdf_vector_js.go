//go:build js && codegen_worker

package main

// The desktop build renders the pin/clock report as a vector PDF with an
// embedded system font. Browser/WASM builds have no local system font files,
// so the report always uses the bitmap HZK16 renderer in pdf_report.go; this
// small stub keeps that fallback path compiling without carrying the desktop
// vector PDF renderer, sfnt parser and font rasterizers in the main WASM.
type reportSystemFont struct{}

func loadReportSystemFont() *reportSystemFont { return nil }

func renderPinClockReportVectorPDF(r *PinClockReport, f *reportSystemFont) ([]byte, error) {
	return nil, nil
}
