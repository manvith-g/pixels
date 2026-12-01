package thumbs

import "testing"

func TestDisplayDims(t *testing.T) {
	p := func(v int) *int { return &v }
	cases := []struct {
		w, h   *int
		tw, th int
		ww, wh int
	}{
		{nil, nil, 1600, 1200, 1600, 1200},         // no metadata: use preview
		{p(4000), p(3000), 1600, 1200, 4000, 3000}, // agrees
		{p(4000), p(3000), 1200, 1600, 3000, 4000}, // rotated: swap
		{p(3000), p(3000), 1200, 1600, 3000, 3000}, // square metadata: keep
		{p(0), p(0), 800, 600, 800, 600},           // zero = unknown
	}
	for i, c := range cases {
		w, h := displayDims(c.w, c.h, c.tw, c.th)
		if w != c.ww || h != c.wh {
			t.Errorf("case %d: got %dx%d want %dx%d", i, w, h, c.ww, c.wh)
		}
	}
}
