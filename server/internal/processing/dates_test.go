package processing

import (
	"testing"
	"time"
)

func TestDateFromFilename(t *testing.T) {
	ts := func(s string) time.Time {
		v, err := time.Parse("2006-01-02 15:04:05", s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	cases := []struct {
		name string
		want string // "" = no date
	}{
		{"IMG_20251214_102231.jpg", "2025-12-14 10:22:31"},
		{"VID_20251214_102231.mp4", "2025-12-14 10:22:31"},
		{"PXL_20251214_102231123.jpg", "2025-12-14 10:22:31"},
		{"IMG20251214102231.jpg", "2025-12-14 10:22:31"},
		{"20251214_102231.jpg", "2025-12-14 10:22:31"},
		{"Screenshot_20251214-102231_Chrome.jpg", "2025-12-14 10:22:31"},
		{"WhatsApp Image 2025-12-14 at 10.22.31.jpeg", "2025-12-14 10:22:31"},
		{"Screenshot 2025-12-14 at 10.22.31.png", "2025-12-14 10:22:31"},
		{"photo_2025-12-14_10-22-31.jpg", "2025-12-14 10:22:31"},
		{"IMG-20251214-WA0001.jpg", "2025-12-14 12:00:00"},
		{"DSC_0042.JPG", ""},
		{"IMG_1234.HEIC", ""},
		{"IMG_20251340_102231.jpg", ""}, // month 13
		{"IMG_20250231_102231.jpg", ""}, // Feb 31
		{"beach.jpg", ""},
	}
	for _, c := range cases {
		got, ok := DateFromFilename(c.name)
		if c.want == "" {
			if ok {
				t.Errorf("%s: expected no date, got %v", c.name, got)
			}
			continue
		}
		if !ok || !got.Equal(ts(c.want)) {
			t.Errorf("%s: got %v (ok=%v), want %s", c.name, got, ok, c.want)
		}
	}
}

func TestResolveTakenAt(t *testing.T) {
	drive := time.Date(2026, 1, 5, 8, 0, 0, 0, time.UTC)

	got, src := ResolveTakenAt("2025:12:14 10:22:31", "IMG_20240101_000000.jpg", drive)
	if src != DateEXIF || got.Day() != 14 {
		t.Errorf("exif should win: %v %s", got, src)
	}
	got, src = ResolveTakenAt("0000:00:00 00:00:00", "IMG_20240101_090000.jpg", drive)
	if src != DateFilename || got.Year() != 2024 {
		t.Errorf("invalid exif should fall back to filename: %v %s", got, src)
	}
	got, src = ResolveTakenAt("", "DSC_0042.JPG", drive)
	if src != DateDrive || !got.Equal(drive) {
		t.Errorf("should fall back to drive created: %v %s", got, src)
	}
	if _, src = ResolveTakenAt("", "x.jpg", time.Time{}); src != DateUnknown {
		t.Errorf("want unknown, got %s", src)
	}
}
