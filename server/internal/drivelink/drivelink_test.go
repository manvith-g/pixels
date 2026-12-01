package drivelink

import (
	"errors"
	"testing"
)

const id = "1AbCdEfGhIjKlMnOpQrStUvWxYz_-123"

func TestParseValid(t *testing.T) {
	cases := []struct {
		in      string
		wantKey string
	}{
		{"https://drive.google.com/drive/folders/" + id, ""},
		{"https://drive.google.com/drive/folders/" + id + "?usp=sharing", ""},
		{"https://drive.google.com/drive/folders/" + id + "?usp=drive_link", ""},
		{"https://drive.google.com/drive/u/1/folders/" + id, ""},
		{"https://drive.google.com/drive/mobile/folders/" + id + "?usp=sharing", ""},
		{"drive.google.com/drive/folders/" + id, ""},
		{"  https://drive.google.com/drive/folders/" + id + "  ", ""},
		{"https://drive.google.com/open?id=" + id, ""},
		{"https://drive.google.com/folderview?id=" + id, ""},
		{"https://drive.google.com/drive/folders/" + id + "?resourcekey=0-abcDEF", "0-abcDEF"},
		{id, ""},
	}
	for _, c := range cases {
		f, err := Parse(c.in)
		if err != nil {
			t.Errorf("Parse(%q) error: %v", c.in, err)
			continue
		}
		if f.ID != id || f.ResourceKey != c.wantKey {
			t.Errorf("Parse(%q) = %+v", c.in, f)
		}
	}
}

func TestParseInvalid(t *testing.T) {
	cases := map[string]error{
		"":                                  ErrInvalid,
		"hello":                             ErrInvalid,
		"https://example.com/folders/" + id: ErrInvalid,
		"https://drive.google.com/drive/my-drive":            ErrInvalid,
		"https://drive.google.com/file/d/" + id + "/view":    ErrFileLink,
		"https://docs.google.com/document/d/" + id + "/edit": ErrFileLink,
		"https://drive.google.com/open?id=x":                 ErrInvalid,
	}
	for in, want := range cases {
		if _, err := Parse(in); !errors.Is(err, want) {
			t.Errorf("Parse(%q) err = %v, want %v", in, err, want)
		}
	}
}
