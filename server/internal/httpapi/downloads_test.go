package httpapi

import "testing"

func TestUniqueName(t *testing.T) {
	used := map[string]int{}
	got := []string{
		uniqueName(used, "IMG_1.jpg"),
		uniqueName(used, "IMG_1.jpg"),
		uniqueName(used, "img_1.JPG"), // case-insensitive filesystems
		uniqueName(used, "IMG_2.jpg"),
	}
	want := []string{"IMG_1.jpg", "IMG_1 (2).jpg", "img_1 (3).JPG", "IMG_2.jpg"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d: got %q want %q", i, got[i], want[i])
		}
	}
}

func TestSanitize(t *testing.T) {
	if got := sanitizeName("../../etc/passwd"); got != "_.._etc_passwd" {
		t.Errorf("sanitizeName = %q", got)
	}
	if got := sanitizePath("Day 1/Priya's phone"); got != "Day 1/Priya's phone" {
		t.Errorf("sanitizePath = %q", got)
	}
	if got := sanitizePath("../x"); got != "photo/x" {
		t.Errorf("sanitizePath traversal = %q", got)
	}
}
