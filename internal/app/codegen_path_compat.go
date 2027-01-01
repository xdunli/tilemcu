package app

import "tilemcu/internal/codegen"

func sanitizeFileBase(s string) string { return codegen.SanitizeFileBase(s) }
