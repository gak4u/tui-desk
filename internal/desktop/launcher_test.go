package desktop

import (
	"strings"
	"testing"
)

func TestScore(t *testing.T) {
	for _, c := range []struct {
		name, q string
		want    int
	}{
		{"htop", "htop", 0},
		{"htop", "ht", 1},
		{"Text Editor", "edi", 2},
		{"git-lfs", "lfs", 2},
		{"lazygit", "git", 3},
		{"btop", "btp", 4},
		{"btop", "bp", -1}, // letters in order count from three
		{"btop", "x", -1},
		{"vim", "v", 1},
	} {
		if got := score(c.name, c.q); got != c.want {
			t.Errorf("score(%q, %q) = %d, want %d", c.name, c.q, got, c.want)
		}
	}
}

func TestWrapName(t *testing.T) {
	for _, c := range []struct {
		name string
		want []string
	}{
		{"Files", []string{"Files"}},
		{"Text Editor (Vim)", []string{"Text Editor", "(Vim)"}},
		{"System Monitor (htop)", []string{"System", "Monitor (h…"}},
		{"verylongprogramname", []string{"verylongpro", "gramname"}},
	} {
		got := wrapName(c.name, 11)
		if strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("wrapName(%q) = %q, want %q", c.name, got, c.want)
		}
	}
}
