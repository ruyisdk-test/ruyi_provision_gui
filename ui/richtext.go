package ui

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type ruyiTextStyle struct {
	bold  bool
	color fyne.ThemeColorName
}

func newRuyiRichText(text string) *widget.RichText {
	rt := widget.NewRichText(ruyiMarkupSegments(text)...)
	rt.Wrapping = fyne.TextWrapWord
	return rt
}

func showRuyiRichMessage(title, text string, window fyne.Window) {
	rt := newRuyiRichText(text)
	scroll := container.NewScroll(rt)
	scroll.SetMinSize(fyne.NewSize(560, 320))
	d := dialog.NewCustom(title, "Close", scroll, window)
	d.Resize(fyne.NewSize(620, 420))
	d.Show()
}

func ruyiMarkupSegments(text string) []widget.RichTextSegment {
	base := ruyiTextStyle{color: theme.ColorNameForeground}
	stack := []ruyiTextStyle{base}
	var segments []widget.RichTextSegment

	for len(text) > 0 {
		start := strings.IndexByte(text, '[')
		if start < 0 {
			segments = appendTextSegment(segments, text, stack[len(stack)-1])
			break
		}
		if start > 0 {
			segments = appendTextSegment(segments, text[:start], stack[len(stack)-1])
			text = text[start:]
		}
		end := strings.IndexByte(text, ']')
		if end < 0 {
			segments = appendTextSegment(segments, text, stack[len(stack)-1])
			break
		}
		tag := text[1:end]
		if tag == "/" {
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
			text = text[end+1:]
			continue
		}
		if style, ok := parseRuyiStyleTag(tag, stack[len(stack)-1]); ok {
			stack = append(stack, style)
			text = text[end+1:]
			continue
		}
		segments = appendTextSegment(segments, text[:end+1], stack[len(stack)-1])
		text = text[end+1:]
	}
	if len(segments) == 0 {
		segments = appendTextSegment(segments, "", base)
	}
	return segments
}

func parseRuyiStyleTag(tag string, inherited ruyiTextStyle) (ruyiTextStyle, bool) {
	style := inherited
	matched := false
	for _, token := range strings.Fields(tag) {
		switch token {
		case "bold":
			style.bold = true
			matched = true
		case "red":
			style.color = theme.ColorNameError
			matched = true
		case "yellow", "orange":
			style.color = theme.ColorNameWarning
			matched = true
		case "green":
			style.color = theme.ColorNameSuccess
			matched = true
		case "blue", "cyan":
			style.color = theme.ColorNameHyperlink
			matched = true
		default:
			return inherited, false
		}
	}
	return style, matched
}

func appendTextSegment(segments []widget.RichTextSegment, text string, style ruyiTextStyle) []widget.RichTextSegment {
	return append(segments, &widget.TextSegment{
		Style: widget.RichTextStyle{
			ColorName: style.color,
			Inline:    true,
			TextStyle: fyne.TextStyle{Bold: style.bold},
		},
		Text: text,
	})
}
