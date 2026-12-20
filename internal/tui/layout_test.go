package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func TestCalculateExplorerLayout(t *testing.T) {
	tests := []struct {
		name    string
		width   int
		height  int
		details int
		want    layoutMode
	}{
		{
			name:    "wide terminal",
			width:   120,
			height:  40,
			details: 20,
			want:    layoutWide,
		},
		{
			name:   "compact terminal",
			width:  80,
			height: 30,
			want:   layoutCompact,
		},
		{
			name:   "minimal terminal",
			width:  40,
			height: 18,
			want:   layoutMinimal,
		},
		{
			name:    "details panel too tall",
			width:   120,
			height:  28,
			details: 25,
			want:    layoutCompact,
		},
		{
			name:   "extremely small terminal",
			width:  1,
			height: 1,
			want:   layoutMinimal,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := calculateExplorerLayout(
				tt.width,
				tt.height,
				7,
				5,
				tt.details,
			)

			if got.mode != tt.want {
				t.Errorf(
					"mode = %v, want %v",
					got.mode,
					tt.want,
				)
			}

			if got.rows < 1 {
				t.Fatal("viewport has no rows")
			}

			if got.listWidth < 1 {
				t.Fatal("list has invalid width")
			}

			if got.mode == layoutWide {
				total := got.listWidth +
					got.detailsWidth + 1

				if total != got.width {
					t.Fatal("incorrect panel widths")
				}
			}
		})
	}
}

func TestLayoutReservesHeaderAndFooter(t *testing.T) {
	layout := calculateExplorerLayout(
		80,
		30,
		7,
		5,
		0,
	)

	used := 7 + 5 + 1 + layout.rows + 2

	if used > 30 {
		t.Fatalf(
			"layout uses %d rows, available 30",
			used,
		)
	}
}

func TestSafeTerminalText(t *testing.T) {
	input := "test\nfile\r\t\x1b[31m"

	got := safeTerminalText(input)

	for _, forbidden := range []string{
		"\n",
		"\r",
		"\t",
		"\x1b",
	} {
		if strings.Contains(got, forbidden) {
			t.Errorf(
				"unsafe character remains: %q",
				forbidden,
			)
		}
	}
}

func TestSafeTerminalTextPreservesUnicode(t *testing.T) {
	input := "Documents മലയാളം 日本語"

	if got := safeTerminalText(input); got != input {
		t.Errorf(
			"Unicode changed: %q",
			got,
		)
	}
}

func TestExplorerUsageBarWidth(t *testing.T) {
	percentages := []float64{
		-10, 0, 0.1, 1, 12.5,
		50, 99.9, 100, 120,
	}

	for _, percent := range percentages {
		for _, width := range []int{1, 5, 10, 20} {
			bar := explorerUsageBar(
				percent,
				width,
			)

			if got := lipgloss.Width(bar); got != width {
				t.Errorf(
					"percent %.1f: width %d, want %d",
					percent,
					got,
					width,
				)
			}
		}
	}
}
