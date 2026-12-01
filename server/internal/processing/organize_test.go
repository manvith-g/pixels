package processing

import (
	"testing"
	"time"
)

func at(s string) time.Time {
	t, err := time.Parse("2006-01-02 15:04", s)
	if err != nil {
		panic(err)
	}
	return t
}

func TestGroupMoments(t *testing.T) {
	items := []Timed{
		{"c", at("2025-12-14 10:50")},
		{"a", at("2025-12-14 10:00")},
		{"b", at("2025-12-14 10:30")},
		{"d", at("2025-12-14 13:00")}, // > 90 min after 10:50 -> new moment
		{"e", at("2025-12-14 23:50")},
		{"f", at("2025-12-15 00:10")}, // 20 min later but next day -> new moment
		{"x", time.Time{}},            // undated: skipped
	}
	got := GroupMoments(items)
	want := [][]string{{"a", "b", "c"}, {"d"}, {"e"}, {"f"}}
	if len(got) != len(want) {
		t.Fatalf("got %d moments, want %d: %+v", len(got), len(want), got)
	}
	for i, m := range got {
		if len(m.IDs) != len(want[i]) {
			t.Fatalf("moment %d: %v want %v", i, m.IDs, want[i])
		}
		for j := range m.IDs {
			if m.IDs[j] != want[i][j] {
				t.Errorf("moment %d: %v want %v", i, m.IDs, want[i])
			}
		}
	}
	if !got[0].Start.Equal(at("2025-12-14 10:00")) || !got[0].End.Equal(at("2025-12-14 10:50")) {
		t.Errorf("moment 0 range = %v – %v", got[0].Start, got[0].End)
	}
}

func ph(v int64) *int64 { return &v }

func TestGroupDuplicates(t *testing.T) {
	base := at("2025-12-14 10:00")
	items := []DupCandidate{
		// Same file uploaded by two friends (identical bytes).
		{ID: "a1", MD5: "m1", T: base, Pixels: 12e6, HasEXIF: true},
		{ID: "a2", MD5: "m1", T: base, Pixels: 12e6, HasEXIF: true},
		// WhatsApp-compressed copy of b1: different bytes, same picture, smaller.
		{ID: "b1", MD5: "m2", PHash: ph(0b1011_0110), T: base.Add(time.Minute), Pixels: 12e6, HasEXIF: true},
		{ID: "b2", MD5: "m3", PHash: ph(0b1011_0111), T: base.Add(2 * time.Minute), Pixels: 2e6},
		// Visually identical but hours apart: different moments, keep both.
		{ID: "c1", MD5: "m4", PHash: ph(0b1011_0110), T: base.Add(5 * time.Hour), Pixels: 12e6},
		// Completely different picture close in time.
		{ID: "d1", MD5: "m5", PHash: ph(^int64(0b1011_0110)), T: base.Add(time.Minute), Pixels: 12e6},
	}
	r := GroupDuplicates(items)

	if r.Group["a1"] != r.Group["a2"] || r.Group["a1"] == "" {
		t.Errorf("exact copies not grouped: %v", r.Group)
	}
	if r.Primary["a1"] == r.Primary["a2"] {
		t.Error("exactly one exact copy should be primary")
	}
	if r.Group["b1"] != r.Group["b2"] || r.Group["b1"] == "" {
		t.Errorf("near-duplicates not grouped: %v", r.Group)
	}
	if !r.Primary["b1"] || r.Primary["b2"] {
		t.Error("the higher-resolution copy should be primary")
	}
	if _, ok := r.Group["c1"]; ok {
		t.Error("same picture hours apart should not be grouped")
	}
	if _, ok := r.Group["d1"]; ok {
		t.Error("different picture should not be grouped")
	}
	if r.Size[r.Group["b1"]] != 2 {
		t.Errorf("group size = %d", r.Size[r.Group["b1"]])
	}
}

func TestIsClutter(t *testing.T) {
	cases := []struct {
		name, mime string
		camera     bool
		w, h       int
		want       bool
	}{
		{"Screenshot_20251214-102231_Chrome.jpg", "image/jpeg", false, 1080, 2400, true},
		{"Screenshot 2025-12-14 at 10.22.31.png", "image/png", false, 2880, 1800, true},
		{"Screen Recording 2025-12-14.mov", "video/quicktime", false, 0, 0, true},
		{"IMG_1234.PNG", "image/png", false, 1170, 2532, true}, // phone-shaped PNG, no camera
		{"IMG_1234.PNG", "image/png", true, 1170, 2532, false}, // camera PNG
		{"logo.png", "image/png", false, 800, 800, false},      // square PNG
		{"IMG_20251214_102231.jpg", "image/jpeg", true, 4000, 3000, false},
	}
	for _, c := range cases {
		if got := IsClutter(c.name, c.mime, c.camera, c.w, c.h); got != c.want {
			t.Errorf("IsClutter(%q) = %v, want %v", c.name, got, c.want)
		}
	}
}
