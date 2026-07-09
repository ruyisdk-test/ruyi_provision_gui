package ui

import (
	"testing"

	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

func TestRuyiMarkupSegmentsStylesText(t *testing.T) {
	segments := ruyiMarkupSegments("[bold green]NOTE[/]: [yellow]check[/]")
	if len(segments) != 3 {
		t.Fatalf("got %d segments", len(segments))
	}
	first := segments[0].(*widget.TextSegment)
	if first.Text != "NOTE" || !first.Style.TextStyle.Bold || first.Style.ColorName != theme.ColorNameSuccess {
		t.Fatalf("unexpected first segment: %#v", first)
	}
	last := segments[2].(*widget.TextSegment)
	if last.Text != "check" || last.Style.ColorName != theme.ColorNameWarning {
		t.Fatalf("unexpected warning segment: %#v", last)
	}
}

func TestRuyiMarkupSegmentsKeepsUnknownTags(t *testing.T) {
	segments := ruyiMarkupSegments("see [unknown]tag[/]")
	if got := segments[1].(*widget.TextSegment).Text; got != "[unknown]" {
		t.Fatalf("got %q", got)
	}
}
