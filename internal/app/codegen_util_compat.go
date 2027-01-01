package app

import "tilemcu/internal/codegen"

func chipIsCortexM(core string) bool { return codegen.ChipIsCortexM(core) }
func chipIs8051(core string) bool    { return codegen.ChipIs8051(core) }

func pinNorm(v string) string                      { return codegen.PinNorm(v) }
func pinPortLine(pin string) (string, int, string) { return codegen.PinPortLine(pin) }
func pinLess(a, b string) bool                     { return codegen.PinLess(a, b) }

func waveKindCode(label string) string     { return codegen.WaveKindCode(label) }
func scopeTriggerCode(label string) string { return codegen.ScopeTriggerCode(label) }
func scopeMetricCode(label string) int     { return codegen.ScopeMetricCode(label) }
func powerMetricCode(label string) int     { return codegen.PowerMetricCode(label) }

func keyIndexParam(v string) int                    { return codegen.KeyIndexParam(v) }
func keyActiveHighParam(v string) int               { return codegen.KeyActiveHighParam(v) }
func keyPullModeParam(v string) int                 { return codegen.KeyPullModeParam(v) }
func keyLimitParam(v string, def, lo, hi int) int   { return codegen.KeyLimitParam(v, def, lo, hi) }
func keyMetricCall(metric string, index int) string { return codegen.KeyMetricCall(metric, index) }
func keypadMetricCode(metric string) int            { return codegen.KeypadMetricCode(metric) }

func lvglWeatherFontSource() string { return codegen.LVGLWeatherFontSource() }
