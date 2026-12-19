package media

import (
	"math"
	"os"
	"path/filepath"
	"sort"
)

// ---------------------------------------------------------------- retention / overwrite

func allCamDirs() []string {
	ents, err := os.ReadDir(RecDir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range ents {
		if CamRE.MatchString(e.Name()) {
			out = append(out, e.Name())
		}
	}
	return out
}

// CleanupRecordings deletes footage older than retentionDays and, when the disk is nearly full
// (free < max(reserveBytesMin, 5 % of the disk)), the oldest footage of all cameras (always keeping
// the two newest files). It returns the number of files removed. Pass DefaultReserveBytes if unsure.
func CleanupRecordings(retentionDays float64, reserveBytesMin int64) int {
	cutoff := nowMs() - int64(retentionDays*86400000)
	removed := 0
	for _, cam := range allCamDirs() {
		for _, name := range listFiles(cam) {
			if s, _ := parseStart(name); s >= cutoff {
				break // sorted: the rest are newer
			}
			if os.Remove(filepath.Join(camDir(cam), name)) == nil {
				removed++
			}
		}
	}
	space := diskSpaceFn()
	reserve := math.Max(float64(reserveBytesMin), float64(space.Total)*0.05)
	if space.Total > 0 && float64(space.Free) < reserve {
		type f struct {
			cam, name string
			start     int64
		}
		var all []f
		for _, cam := range allCamDirs() {
			for _, name := range listFiles(cam) {
				s, _ := parseStart(name)
				all = append(all, f{cam, name, s})
			}
		}
		sort.SliceStable(all, func(a, b int) bool { return all[a].start < all[b].start })
		need := reserve - float64(space.Free)
		n := len(all) - 2
		if n < 0 {
			n = 0
		}
		for _, x := range all[:n] {
			if need <= 0 {
				break
			}
			p := filepath.Join(camDir(x.cam), x.name)
			st, err := os.Stat(p)
			if err != nil {
				continue
			}
			if os.Remove(p) == nil {
				need -= float64(st.Size())
				removed++
			}
		}
	}
	return removed
}
