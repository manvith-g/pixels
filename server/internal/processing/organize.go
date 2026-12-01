package processing

import (
	"math/bits"
	"path"
	"sort"
	"strings"
	"time"
)

// ---------- moments ----------

// MomentGap is the pause in shooting that starts a new moment.
const MomentGap = 90 * time.Minute

type Timed struct {
	ID string
	T  time.Time // zero = unknown date
}

// Moment is a burst of activity: photos taken close together on the same day.
type Moment struct {
	Start, End time.Time
	IDs        []string
}

// GroupMoments splits photos into moments: a new moment starts after a gap longer than
// MomentGap or when the (wall-clock) day changes. Undated photos are left out.
func GroupMoments(items []Timed) []Moment {
	dated := make([]Timed, 0, len(items))
	for _, it := range items {
		if !it.T.IsZero() {
			dated = append(dated, it)
		}
	}
	sort.SliceStable(dated, func(i, j int) bool { return dated[i].T.Before(dated[j].T) })

	var out []Moment
	for _, it := range dated {
		n := len(out)
		if n > 0 {
			last := &out[n-1]
			if it.T.Sub(last.End) <= MomentGap && sameDay(it.T, last.End) {
				last.End = it.T
				last.IDs = append(last.IDs, it.ID)
				continue
			}
		}
		out = append(out, Moment{Start: it.T, End: it.T, IDs: []string{it.ID}})
	}
	return out
}

func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

// ---------- duplicates ----------

const (
	// NearDupDistance is the max perceptual-hash Hamming distance for "same picture".
	// Conservative on purpose: hiding a distinct photo is worse than showing a duplicate.
	NearDupDistance = 6
	// NearDupWindow: near-duplicates must also be taken close together.
	NearDupWindow = 10 * time.Minute
)

type DupCandidate struct {
	ID       string
	MD5      string // exact content match
	PHash    *int64 // nil until the thumbnail is processed
	T        time.Time
	Pixels   int64
	HasEXIF  bool
	SizeByte int64
}

// DupResult maps a photo to its group. Photos with no duplicates are absent.
type DupResult struct {
	Group   map[string]string // photo ID -> group ID (the primary's ID)
	Primary map[string]bool   // photo ID -> is the copy we show
	Size    map[string]int    // group ID -> number of photos in the group
}

// GroupDuplicates finds exact copies (same MD5) and near-duplicates (visually identical
// and taken within NearDupWindow), and picks the best copy of each group to show:
// highest resolution, then has a camera date, then larger file, then stable by ID.
func GroupDuplicates(items []DupCandidate) DupResult {
	uf := newUnionFind(len(items))

	byMD5 := map[string]int{}
	for i, it := range items {
		if it.MD5 == "" {
			continue
		}
		if j, ok := byMD5[it.MD5]; ok {
			uf.union(i, j)
		} else {
			byMD5[it.MD5] = i
		}
	}

	// Near-duplicates: sort by time and only compare within the window.
	idx := make([]int, 0, len(items))
	for i, it := range items {
		if it.PHash != nil && !it.T.IsZero() {
			idx = append(idx, i)
		}
	}
	sort.Slice(idx, func(a, b int) bool { return items[idx[a]].T.Before(items[idx[b]].T) })
	for a := 0; a < len(idx); a++ {
		ia := items[idx[a]]
		for b := a + 1; b < len(idx); b++ {
			ib := items[idx[b]]
			if ib.T.Sub(ia.T) > NearDupWindow {
				break
			}
			if bits.OnesCount64(uint64(*ia.PHash)^uint64(*ib.PHash)) <= NearDupDistance {
				uf.union(idx[a], idx[b])
			}
		}
	}

	members := map[int][]int{}
	for i := range items {
		r := uf.find(i)
		members[r] = append(members[r], i)
	}

	res := DupResult{Group: map[string]string{}, Primary: map[string]bool{}, Size: map[string]int{}}
	for _, m := range members {
		if len(m) < 2 {
			continue
		}
		best := m[0]
		for _, i := range m[1:] {
			if better(items[i], items[best]) {
				best = i
			}
		}
		gid := items[best].ID
		res.Size[gid] = len(m)
		for _, i := range m {
			res.Group[items[i].ID] = gid
			res.Primary[items[i].ID] = i == best
		}
	}
	return res
}

func better(a, b DupCandidate) bool {
	if a.Pixels != b.Pixels {
		return a.Pixels > b.Pixels
	}
	if a.HasEXIF != b.HasEXIF {
		return a.HasEXIF
	}
	if a.SizeByte != b.SizeByte {
		return a.SizeByte > b.SizeByte
	}
	return a.ID < b.ID
}

type unionFind struct{ parent []int }

func newUnionFind(n int) *unionFind {
	p := make([]int, n)
	for i := range p {
		p[i] = i
	}
	return &unionFind{p}
}

func (u *unionFind) find(x int) int {
	for u.parent[x] != x {
		u.parent[x] = u.parent[u.parent[x]]
		x = u.parent[x]
	}
	return x
}

func (u *unionFind) union(a, b int) { u.parent[u.find(a)] = u.find(b) }

// ---------- clutter ----------

// IsClutter flags screenshots and screen recordings. They're hidden from the gallery by
// default (never deleted); users can show them with a toggle.
func IsClutter(name, mime string, hasCamera bool, w, h int) bool {
	lower := strings.ToLower(path.Base(name))
	for _, kw := range []string{"screenshot", "screen shot", "screen_shot", "screenrecord", "screen recording", "screen_recording", "scrnli_"} {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	// PNGs with no camera info at phone-screen proportions are almost always screenshots.
	if mime == "image/png" && !hasCamera && w > 0 && h > 0 {
		long, short := max(w, h), min(w, h)
		ratio := float64(long) / float64(short)
		if ratio >= 1.7 && ratio <= 2.4 {
			return true
		}
	}
	return false
}
