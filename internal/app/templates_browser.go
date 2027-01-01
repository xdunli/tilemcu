//go:build js

package app

// In the browser build template metadata is not compiled into wasm; it is
// populated lazily by lazyTemplateCatalog() from the project_templates chunk.
var presetProjectTemplateMeta []ProjectTemplate
