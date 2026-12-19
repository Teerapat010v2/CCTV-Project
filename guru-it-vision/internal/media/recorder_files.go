package media

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"
)

// ---------------------------------------------------------------- files

func camDir(camID string) string { return filepath.Join(RecDir, camID) }

func parseStart(name string) (int64, bool) {
	m := fileRE.FindStringSubmatch(name)
	if m == nil {
		return 0, false
	}
	n := make([]int, 6)
	for i := range n {
		n[i], _ = strconv.Atoi(m[i+1])
	}
	return time.Date(n[0], time.Month(n[1]), n[2], n[3], n[4], n[5], 0, time.UTC).UnixMilli(), true
}

func listFiles(camID string) []string {
	ents, err := os.ReadDir(camDir(camID))
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range ents {
		if fileRE.MatchString(e.Name()) {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

// Segment is one recorded file overlapping a time range (JSON fields as in Node).
type Segment struct {
	Name  string `json:"name"`
	Start int64  `json:"start"`
	End   int64  `json:"end"`
	Size  int64  `json:"size"`
}

// Segments lists the files overlapping [fromMs, toMs) (UTC milliseconds), oldest first.
func Segments(camID string, fromMs, toMs int64) []Segment {
	out := []Segment{}
	if !CamRE.MatchString(camID) {
		return out
	}
	for _, name := range listFiles(camID) {
		start, _ := parseStart(name)
		if start >= toMs || start < fromMs-(SegmentSec+120)*1000 {
			continue
		}
		st, err := os.Stat(filepath.Join(camDir(camID), name))
		if err != nil {
			continue
		}
		end := st.ModTime().UnixMilli()
		if lim := start + (SegmentSec+60)*1000; end > lim {
			end = lim
		}
		if end <= fromMs || st.Size() < 1024 {
			continue
		}
		if end < start+1000 {
			end = start + 1000
		}
		out = append(out, Segment{Name: name, Start: start, End: end, Size: st.Size()})
	}
	return out
}

// FilePath returns the path of a recording file, or "" when camID or name are not valid
// (this is the path-traversal guard).
func FilePath(camID, name string) string {
	if !CamRE.MatchString(camID) || !fileRE.MatchString(name) {
		return ""
	}
	return filepath.Join(camDir(camID), name)
}
