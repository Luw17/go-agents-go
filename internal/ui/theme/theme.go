package theme

import (
	"fmt"
	"image/color"

	"fyne.io/fyne/v2"
	fyneTheme "fyne.io/fyne/v2/theme"
)

// Options controls user-customizable theme settings persisted in Preferences.
type Options struct {
	SurfacePalette string  // "midnight", "obsidian", "nord", "dracula", "light_clean", "light_warm"
	Accent         string  // "indigo", "blue", "emerald", "amber", "rose", "purple", "cyan", "neutral"
	IconColor      string  // "auto", "light", "muted", "accent", "cyan", "amber", "emerald", "dark"
	FontSizePx     float32 // 11..20
	CodeFontSizePx float32 // 10..18
}

// Active typography sizes & icon color hex (used by custom canvas.Text and dynamic SVG icons).
var (
	FontSizeUI   float32 = 13
	FontSizeCode float32 = 12
	IconColorHex string  = "#DCE3F2"
)

// Custom Fyne theme color names used by the editorial chat Markdown renderer.
const (
	ColorNameBodyText   fyne.ThemeColorName = "goagentsgo_body_text"
	ColorNameInlineCode fyne.ThemeColorName = "goagentsgo_inline_code"
)

// Active palette colors (updated whenever New() is called so custom cards stay in sync).
var (
	Bg           = color.NRGBA{R: 13, G: 16, B: 23, A: 255}
	Surface      = color.NRGBA{R: 19, G: 23, B: 34, A: 255}
	Card         = color.NRGBA{R: 25, G: 30, B: 44, A: 255}
	CardElevated = color.NRGBA{R: 31, G: 37, B: 54, A: 255}
	CodeBg       = color.NRGBA{R: 26, G: 31, B: 43, A: 255}
	UserCard     = color.NRGBA{R: 30, G: 36, B: 60, A: 255}
	Border       = color.NRGBA{R: 38, G: 45, B: 64, A: 255}
	BorderAccent = color.NRGBA{R: 79, G: 84, B: 196, A: 255}
	Primary      = color.NRGBA{R: 99, G: 102, B: 241, A: 255}
	Hover        = color.NRGBA{R: 35, G: 42, B: 60, A: 255}
	Text         = color.NRGBA{R: 236, G: 240, B: 248, A: 255}
	BodyText     = color.NRGBA{R: 210, G: 217, B: 230, A: 255}
	InlineCode   = color.NRGBA{R: 147, G: 197, B: 253, A: 255}
	Muted        = color.NRGBA{R: 138, G: 148, B: 168, A: 255}
	Gutter       = color.NRGBA{R: 92, G: 102, B: 122, A: 255}

	Green   = color.NRGBA{R: 74, G: 222, B: 128, A: 255}
	GreenBg = color.NRGBA{R: 18, G: 43, B: 30, A: 255}
	Red     = color.NRGBA{R: 248, G: 113, B: 113, A: 255}
	RedBg   = color.NRGBA{R: 49, G: 22, B: 27, A: 255}
	Amber   = color.NRGBA{R: 251, G: 191, B: 36, A: 255}
	AmberBg = color.NRGBA{R: 48, G: 36, B: 16, A: 255}
	Cyan    = color.NRGBA{R: 56, G: 189, B: 248, A: 255}
	HunkBg  = color.NRGBA{R: 23, G: 34, B: 54, A: 255}
)

var accentMap = map[string]color.NRGBA{
	"indigo":  {R: 99, G: 102, B: 241, A: 255},
	"blue":    {R: 59, G: 130, B: 246, A: 255},
	"emerald": {R: 16, G: 185, B: 129, A: 255},
	"green":   {R: 34, G: 197, B: 94, A: 255},
	"amber":   {R: 245, G: 158, B: 11, A: 255},
	"rose":    {R: 244, G: 63, B: 94, A: 255},
	"purple":  {R: 168, G: 85, B: 247, A: 255},
	"cyan":    {R: 6, G: 182, B: 212, A: 255},
	"neutral": {R: 148, G: 163, B: 184, A: 255},
}

// AntigravityTheme implements fyne.Theme with customizable surface palette, accent, and typography.
type AntigravityTheme struct {
	opts    Options
	isLight bool
}

func New(opts Options) fyne.Theme {
	if opts.SurfacePalette == "" {
		opts.SurfacePalette = "midnight"
	}
	if opts.Accent == "" {
		opts.Accent = "indigo"
	}
	if opts.FontSizePx < 10 || opts.FontSizePx > 22 {
		opts.FontSizePx = 13
	}
	if opts.CodeFontSizePx < 9 || opts.CodeFontSizePx > 20 {
		opts.CodeFontSizePx = 12
	}
	FontSizeUI = opts.FontSizePx
	FontSizeCode = opts.CodeFontSizePx

	isLight := applyPalette(opts)
	IconColorHex = resolveIconHex(opts.IconColor, isLight)
	return &AntigravityTheme{opts: opts, isLight: isLight}
}

func resolveIconHex(pref string, isLight bool) string {
	switch pref {
	case "light":
		return "#F1F5F9"
	case "muted":
		return colorToHex(Muted)
	case "accent":
		return colorToHex(Primary)
	case "cyan":
		return colorToHex(Cyan)
	case "amber":
		return colorToHex(Amber)
	case "emerald":
		return colorToHex(Green)
	case "dark":
		return "#1E293B"
	default: // "auto"
		if isLight {
			return "#2B3448"
		}
		return "#DCE3F2"
	}
}

func colorToHex(c color.NRGBA) string {
	return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
}

func applyPalette(opts Options) bool {
	acc, ok := accentMap[opts.Accent]
	if !ok {
		acc = accentMap["indigo"]
	}
	Primary = acc
	BorderAccent = color.NRGBA{R: acc.R, G: acc.G, B: acc.B, A: 180}

	switch opts.SurfacePalette {
	case "light_clean":
		Bg = color.NRGBA{R: 244, G: 246, B: 250, A: 255}
		Surface = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
		Card = color.NRGBA{R: 237, G: 241, B: 247, A: 255}
		CardElevated = color.NRGBA{R: 226, G: 232, B: 242, A: 255}
		CodeBg = color.NRGBA{R: 238, G: 242, B: 248, A: 255}
		UserCard = color.NRGBA{R: 235, G: 240, B: 255, A: 255}
		Border = color.NRGBA{R: 212, G: 218, B: 230, A: 255}
		Hover = color.NRGBA{R: 225, G: 231, B: 242, A: 255}
		Text = color.NRGBA{R: 18, G: 23, B: 34, A: 255}
		BodyText = color.NRGBA{R: 42, G: 50, B: 66, A: 255}
		InlineCode = color.NRGBA{R: 3, G: 105, B: 161, A: 255}
		Muted = color.NRGBA{R: 98, G: 110, B: 130, A: 255}
		Gutter = color.NRGBA{R: 130, G: 140, B: 158, A: 255}
		setLightSemantics()
		return true

	case "light_warm":
		Bg = color.NRGBA{R: 248, G: 245, B: 240, A: 255}
		Surface = color.NRGBA{R: 255, G: 253, B: 249, A: 255}
		Card = color.NRGBA{R: 242, G: 237, B: 229, A: 255}
		CardElevated = color.NRGBA{R: 234, G: 227, B: 216, A: 255}
		CodeBg = color.NRGBA{R: 240, G: 235, B: 226, A: 255}
		UserCard = color.NRGBA{R: 238, G: 236, B: 248, A: 255}
		Border = color.NRGBA{R: 219, G: 211, B: 199, A: 255}
		Hover = color.NRGBA{R: 233, G: 226, B: 215, A: 255}
		Text = color.NRGBA{R: 28, G: 25, B: 22, A: 255}
		BodyText = color.NRGBA{R: 54, G: 49, B: 44, A: 255}
		InlineCode = color.NRGBA{R: 154, G: 52, B: 18, A: 255}
		Muted = color.NRGBA{R: 112, G: 104, B: 96, A: 255}
		Gutter = color.NRGBA{R: 142, G: 134, B: 124, A: 255}
		setLightSemantics()
		return true

	case "obsidian":
		Bg = color.NRGBA{R: 12, G: 12, B: 14, A: 255}
		Surface = color.NRGBA{R: 18, G: 18, B: 22, A: 255}
		Card = color.NRGBA{R: 26, G: 26, B: 31, A: 255}
		CardElevated = color.NRGBA{R: 34, G: 34, B: 40, A: 255}
		CodeBg = color.NRGBA{R: 28, G: 28, B: 33, A: 255}
		UserCard = color.NRGBA{R: 28, G: 30, B: 46, A: 255}
		Border = color.NRGBA{R: 42, G: 42, B: 50, A: 255}
		Hover = color.NRGBA{R: 36, G: 36, B: 44, A: 255}
		Text = color.NRGBA{R: 244, G: 244, B: 248, A: 255}
		BodyText = color.NRGBA{R: 214, G: 216, B: 224, A: 255}
		InlineCode = color.NRGBA{R: 147, G: 197, B: 253, A: 255}
		Muted = color.NRGBA{R: 146, G: 146, B: 160, A: 255}
		Gutter = color.NRGBA{R: 96, G: 96, B: 110, A: 255}
		setDarkSemantics()
		return false

	case "nord":
		Bg = color.NRGBA{R: 36, G: 41, B: 51, A: 255}
		Surface = color.NRGBA{R: 46, G: 52, B: 64, A: 255}
		Card = color.NRGBA{R: 55, G: 62, B: 77, A: 255}
		CardElevated = color.NRGBA{R: 64, G: 72, B: 89, A: 255}
		CodeBg = color.NRGBA{R: 48, G: 54, B: 67, A: 255}
		UserCard = color.NRGBA{R: 58, G: 68, B: 92, A: 255}
		Border = color.NRGBA{R: 76, G: 86, B: 106, A: 255}
		Hover = color.NRGBA{R: 67, G: 76, B: 94, A: 255}
		Text = color.NRGBA{R: 240, G: 243, B: 248, A: 255}
		BodyText = color.NRGBA{R: 216, G: 222, B: 233, A: 255}
		InlineCode = color.NRGBA{R: 136, G: 192, B: 208, A: 255}
		Muted = color.NRGBA{R: 165, G: 177, B: 198, A: 255}
		Gutter = color.NRGBA{R: 120, G: 132, B: 156, A: 255}
		setDarkSemantics()
		return false

	case "dracula":
		Bg = color.NRGBA{R: 24, G: 25, B: 36, A: 255}
		Surface = color.NRGBA{R: 34, G: 36, B: 52, A: 255}
		Card = color.NRGBA{R: 44, G: 47, B: 66, A: 255}
		CardElevated = color.NRGBA{R: 54, G: 58, B: 82, A: 255}
		CodeBg = color.NRGBA{R: 38, G: 40, B: 58, A: 255}
		UserCard = color.NRGBA{R: 56, G: 50, B: 86, A: 255}
		Border = color.NRGBA{R: 68, G: 71, B: 98, A: 255}
		Hover = color.NRGBA{R: 58, G: 62, B: 88, A: 255}
		Text = color.NRGBA{R: 248, G: 248, B: 252, A: 255}
		BodyText = color.NRGBA{R: 220, G: 222, B: 238, A: 255}
		InlineCode = color.NRGBA{R: 139, G: 233, B: 253, A: 255}
		Muted = color.NRGBA{R: 162, G: 166, B: 196, A: 255}
		Gutter = color.NRGBA{R: 112, G: 116, B: 148, A: 255}
		setDarkSemantics()
		return false

	default: // "midnight"
		Bg = color.NRGBA{R: 13, G: 16, B: 23, A: 255}
		Surface = color.NRGBA{R: 19, G: 23, B: 34, A: 255}
		Card = color.NRGBA{R: 25, G: 30, B: 44, A: 255}
		CardElevated = color.NRGBA{R: 31, G: 37, B: 54, A: 255}
		CodeBg = color.NRGBA{R: 26, G: 31, B: 43, A: 255}
		UserCard = color.NRGBA{R: 30, G: 36, B: 60, A: 255}
		Border = color.NRGBA{R: 38, G: 45, B: 64, A: 255}
		Hover = color.NRGBA{R: 35, G: 42, B: 60, A: 255}
		Text = color.NRGBA{R: 236, G: 240, B: 248, A: 255}
		BodyText = color.NRGBA{R: 210, G: 217, B: 230, A: 255}
		InlineCode = color.NRGBA{R: 147, G: 197, B: 253, A: 255}
		Muted = color.NRGBA{R: 138, G: 148, B: 168, A: 255}
		Gutter = color.NRGBA{R: 92, G: 102, B: 122, A: 255}
		setDarkSemantics()
		return false
	}
}

func setDarkSemantics() {
	Green = color.NRGBA{R: 74, G: 222, B: 128, A: 255}
	GreenBg = color.NRGBA{R: 18, G: 43, B: 30, A: 255}
	Red = color.NRGBA{R: 248, G: 113, B: 113, A: 255}
	RedBg = color.NRGBA{R: 49, G: 22, B: 27, A: 255}
	Amber = color.NRGBA{R: 251, G: 191, B: 36, A: 255}
	AmberBg = color.NRGBA{R: 48, G: 36, B: 16, A: 255}
	Cyan = color.NRGBA{R: 56, G: 189, B: 248, A: 255}
	HunkBg = color.NRGBA{R: 23, G: 34, B: 54, A: 255}
}

func setLightSemantics() {
	Green = color.NRGBA{R: 21, G: 128, B: 61, A: 255}
	GreenBg = color.NRGBA{R: 220, G: 252, B: 231, A: 255}
	Red = color.NRGBA{R: 185, G: 28, B: 28, A: 255}
	RedBg = color.NRGBA{R: 254, G: 226, B: 226, A: 255}
	Amber = color.NRGBA{R: 180, G: 83, B: 9, A: 255}
	AmberBg = color.NRGBA{R: 254, G: 243, B: 199, A: 255}
	Cyan = color.NRGBA{R: 3, G: 105, B: 161, A: 255}
	HunkBg = color.NRGBA{R: 224, G: 242, B: 254, A: 255}
}

func (t *AntigravityTheme) Color(name fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	variant := fyneTheme.VariantDark
	if t.isLight {
		variant = fyneTheme.VariantLight
	}

	switch name {
	case fyneTheme.ColorNameBackground:
		return Bg
	case fyneTheme.ColorNameOverlayBackground, fyneTheme.ColorNameMenuBackground:
		return Surface
	case fyneTheme.ColorNameInputBackground:
		return Card
	case fyneTheme.ColorNameButton:
		return Card
	case fyneTheme.ColorNameHover:
		return Hover
	case fyneTheme.ColorNameSelection:
		return color.NRGBA{R: Primary.R, G: Primary.G, B: Primary.B, A: 64}
	case fyneTheme.ColorNamePrimary, fyneTheme.ColorNameFocus:
		return Primary
	case fyneTheme.ColorNameForeground:
		return Text
	case ColorNameBodyText:
		return BodyText
	case ColorNameInlineCode:
		return InlineCode
	case fyneTheme.ColorNamePlaceHolder, fyneTheme.ColorNameDisabled:
		return Muted
	case fyneTheme.ColorNameSeparator, fyneTheme.ColorNameInputBorder:
		return Border
	case fyneTheme.ColorNameSuccess:
		return Green
	case fyneTheme.ColorNameError:
		return Red
	case fyneTheme.ColorNameWarning:
		return Amber
	case fyneTheme.ColorNameScrollBar:
		return color.NRGBA{R: 100, G: 112, B: 138, A: 140}
	default:
		return fyneTheme.DefaultTheme().Color(name, variant)
	}
}

func (t *AntigravityTheme) Font(style fyne.TextStyle) fyne.Resource {
	return fyneTheme.DefaultTheme().Font(style)
}

func (t *AntigravityTheme) Icon(name fyne.ThemeIconName) fyne.Resource {
	return fyneTheme.DefaultTheme().Icon(name)
}

func (t *AntigravityTheme) Size(name fyne.ThemeSizeName) float32 {
	base := t.opts.FontSizePx
	switch name {
	case fyneTheme.SizeNameText:
		return base
	case fyneTheme.SizeNameSubHeadingText:
		return base + 2.5
	case fyneTheme.SizeNameHeadingText:
		return base + 5
	case fyneTheme.SizeNamePadding:
		return 5
	case fyneTheme.SizeNameInnerPadding:
		return 7
	case fyneTheme.SizeNameInlineIcon:
		return 16
	case fyneTheme.SizeNameInputRadius:
		return 6
	case fyneTheme.SizeNameSelectionRadius:
		return 6
	case fyneTheme.SizeNameScrollBar:
		return 8
	case fyneTheme.SizeNameScrollBarSmall:
		return 3
	default:
		return fyneTheme.DefaultTheme().Size(name)
	}
}
