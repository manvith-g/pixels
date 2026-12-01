// Package processing holds pure functions that organise photos: capture dates, moments,
// duplicates and clutter. No I/O, so everything here is unit-tested.
package processing

import (
	"regexp"
	"strconv"
	"time"
)

// Where a photo's capture time came from (stored in drive_files.taken_at_source).
const (
	DateEXIF     = "exif"
	DateFilename = "filename"
	DateDrive    = "drive_created"
	DateUnknown  = "unknown"
)

// Capture times carry no time zone (cameras record local wall-clock time), so we store
// them as UTC values that represent that wall-clock time.

// ResolveTakenAt picks the best capture time: EXIF, then a date in the filename, then
// when the file was added to Drive.
func ResolveTakenAt(exifTime, filename string, driveCreated time.Time) (time.Time, string) {
	if t, ok := parseEXIF(exifTime); ok {
		return t, DateEXIF
	}
	if t, ok := DateFromFilename(filename); ok {
		return t, DateFilename
	}
	if !driveCreated.IsZero() {
		return driveCreated.UTC(), DateDrive
	}
	return time.Time{}, DateUnknown
}

func parseEXIF(s string) (time.Time, bool) {
	if s == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{"2006:01:02 15:04:05", "2006-01-02 15:04:05", "2006:01:02 15:04"} {
		if t, err := time.Parse(layout, s); err == nil && plausible(t) {
			return t, true
		}
	}
	return time.Time{}, false
}

var (
	// 20251214_102231, 20251214-102231, IMG20251214102231, PXL_20251214_102231123,
	// 2025-12-14 at 10.22.31, 2025-12-14_10-22-31, 2025-12-14 10:22:31
	dateTimeRe = regexp.MustCompile(`(?:^|\D)(20\d{2})[-_.]?(\d{2})[-_.]?(\d{2})(?:[ _T-]|[ _]at[ _])?(\d{2})[-_.:]?(\d{2})[-_.:]?(\d{2})`)
	// IMG-20251214-WA0001 (WhatsApp: date only)
	dateOnlyRe = regexp.MustCompile(`(?:^|\D)(20\d{2})[-_]?(\d{2})[-_]?(\d{2})(?:\D|$)`)
)

// DateFromFilename finds a capture date/time embedded in common phone and app filenames.
func DateFromFilename(name string) (time.Time, bool) {
	if m := dateTimeRe.FindStringSubmatch(name); m != nil {
		if t, ok := build(m[1], m[2], m[3], m[4], m[5], m[6]); ok {
			return t, true
		}
	}
	if m := dateOnlyRe.FindStringSubmatch(name); m != nil {
		// Midday so the photo lands on the right day in any time zone display.
		if t, ok := build(m[1], m[2], m[3], "12", "00", "00"); ok {
			return t, true
		}
	}
	return time.Time{}, false
}

func build(y, mo, d, h, mi, s string) (time.Time, bool) {
	n := func(v string) int { i, _ := strconv.Atoi(v); return i }
	Y, M, D, H, Mi, S := n(y), n(mo), n(d), n(h), n(mi), n(s)
	if M < 1 || M > 12 || D < 1 || D > 31 || H > 23 || Mi > 59 || S > 59 {
		return time.Time{}, false
	}
	t := time.Date(Y, time.Month(M), D, H, Mi, S, 0, time.UTC)
	if t.Day() != D || !plausible(t) { // rejects 2025-02-31 etc.
		return time.Time{}, false
	}
	return t, true
}

func plausible(t time.Time) bool {
	return t.Year() >= 1990 && t.Before(time.Now().AddDate(0, 0, 2))
}
