package i18n

import "github.com/egoist/mygo/ui"

// textT is a drop-in replacement for ui.Text(c, s) that translates s through
// the active external language pack. Every screen is rebuilt each frame, so a
// language change becomes visible on the next redraw.
func TextT(c *ui.Context, s string) ui.Element {
	return ui.Text(c, T(s))
}

func ButtonT(c *ui.Context, label string) ui.Element {
	return ui.Button(c, T(label))
}

func PrimaryButtonT(c *ui.Context, label string) ui.Element {
	return ui.PrimaryButton(c, T(label))
}

func CheckboxT(c *ui.Context, bind *bool, label string) ui.Element {
	return ui.Checkbox(c, bind, T(label))
}
