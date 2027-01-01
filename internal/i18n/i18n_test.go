//go:build !js

package i18n

import (
	"strings"
	"testing"
)

func resetLocaleForTest() {
	ResetActiveLocale()
}

func TestI18nNormalizeLocaleAliases(t *testing.T) {
	cases := map[string]string{
		"zh":        "zh-CN",
		"zh_CN":     "zh-CN",
		"zh-Hans":   "zh-CN",
		"en-US":     "en",
		"EN_gb":     "en",
		"fr-FR":     "fr",
		"de-DE":     "de",
		"es-ES":     "es",
		"ja-JP":     "ja",
		"":          "",
		"ru-RU":     "",
		"not-local": "",
	}
	for in, want := range cases {
		if got := NormalizeLocale(in); got != want {
			t.Errorf("NormalizeLocale(%q) = %q, want %q", in, got, want)
		}
	}
	for _, spec := range SupportedLocales {
		if got := LocaleCodeByNativeName(spec.NativeName); got != spec.Code {
			t.Errorf("LocaleCodeByNativeName(%q) = %q, want %q", spec.NativeName, got, spec.Code)
		}
		if got := LocaleNativeName(spec.Code); got != spec.NativeName {
			t.Errorf("LocaleNativeName(%q) = %q, want %q", spec.Code, got, spec.NativeName)
		}
	}
}

func TestI18nExternalLanguageFiles(t *testing.T) {
	resetLocaleForTest()
	defer resetLocaleForTest()

	for _, spec := range SupportedLocales {
		if spec.Code == DefaultLocale {
			continue
		}
		bundle, err := LoadLocaleBundleExternal(spec.Code)
		if err != nil {
			t.Fatalf("load %s: %v", spec.Code, err)
		}
		if bundle.Locale != spec.Code || bundle.NativeName != spec.NativeName {
			t.Fatalf("unexpected metadata for %s: %+v", spec.Code, bundle)
		}
		if bundle.Messages["工程设置"] == "" {
			t.Fatalf("%s missing core translation", spec.Code)
		}
		if len(bundle.patterns) == 0 {
			t.Fatalf("%s did not compile printf patterns", spec.Code)
		}
		SetActiveLocaleBundle(spec.Code, bundle)
		if got := ActiveLocaleCode(); got != spec.Code {
			t.Fatalf("active locale = %q, want %q", got, spec.Code)
		}
		if got := T("工程设置"); got == "工程设置" {
			t.Fatalf("%s translation not applied: %q", spec.Code, got)
		}
		if got := T("缩放 150%"); bundle.Locale == "en" && got != "Zoom 150%" {
			t.Fatalf("en pattern translation = %q, want Zoom 150%%", got)
		}
		if got := T("未知的工程设置"); spec.Code == "en" && !strings.Contains(got, "Project Settings") {
			t.Fatalf("en term fallback = %q", got)
		}
	}

	// Switching back to Chinese uses the compiled-in baseline.
	SetActiveLocaleBundle(DefaultLocale, nil)
	if got := T("工程设置"); got != "工程设置" {
		t.Fatalf("zh-CN baseline changed: %q", got)
	}
}

func TestI18nBundleValidationAndPatterns(t *testing.T) {
	raw := []byte(`{"locale":"en","messages":{"已复制 %s":"Copied %s","缩放 %d%%":"Zoom %d%%"},"terms":{"工程":"Project "}}`)
	b, err := LoadLocaleBundleFromBytes("en-US", raw)
	if err != nil {
		t.Fatalf("load bundle: %v", err)
	}
	if b.Locale != "en" {
		t.Fatalf("normalized locale = %q", b.Locale)
	}
	resetLocaleForTest()
	defer resetLocaleForTest()
	SetActiveLocaleBundle("en", b)
	if got := T("已复制 文件"); got != "Copied 文件" {
		t.Fatalf("pattern = %q", got)
	}
	if got := T("缩放 75%"); got != "Zoom 75%" {
		t.Fatalf("percent pattern = %q", got)
	}
	if got := T("打开工程"); got != "打开Project " && got != "打开Project" {
		t.Fatalf("term fallback = %q", got)
	}
	if _, err := LoadLocaleBundleFromBytes("en", []byte(`{"locale":"fr","messages":{}}`)); err == nil {
		t.Fatal("expected locale mismatch error")
	}
	if _, err := LoadLocaleBundleFromBytes("ru", []byte(`{}`)); err == nil {
		t.Fatal("expected unsupported locale error")
	}
}
