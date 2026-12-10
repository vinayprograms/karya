package pp

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// themeColor maps resolved ANSI/hex colors onto a fixed contrast-tested palette.
// CSS never contains configuration strings. Each pair has contrast >=4.5:1
// against the planner's light/dark surfaces, including neutral fallbacks.
func themeColor(raw string) (string, string) {
	ansi := []string{"#202124", "#a32020", "#246b35", "#795400", "#1849a9", "#753476", "#16666b", "#535866", "#535866", "#a32020", "#246b35", "#795400", "#1849a9", "#753476", "#16666b", "#535866"}
	if i, e := strconv.Atoi(raw); e == nil && i >= 0 && i < len(ansi) {
		raw = ansi[i]
	}
	if len(raw) != 7 || raw[0] != '#' {
		return "#535866", "#bdc3d4"
	}
	n, e := strconv.ParseUint(raw[1:], 16, 24)
	if e != nil {
		return "#535866", "#bdc3d4"
	}
	r, g, b := float64(n>>16), float64(n>>8&255), float64(n&255)
	hi := math.Max(r, math.Max(g, b))
	lo := math.Min(r, math.Min(g, b))
	if hi-lo < 32 {
		return "#535866", "#bdc3d4"
	}
	switch {
	case r == hi && b > g+24:
		return "#753476", "#e4a9e5"
	case r == hi && g > b+24:
		return "#795400", "#ffcf70"
	case r == hi:
		return "#a32020", "#ffb4ab"
	case g == hi && b > r+24:
		return "#16666b", "#96c5cd"
	case g == hi:
		return "#246b35", "#a0d5aa"
	default:
		return "#1849a9", "#9cc2ff"
	}
}
func (s *storeReader) PlannerTheme() string {
	colors := s.cfg.Colors
	var light, dark strings.Builder
	for _, v := range []struct{ class, color string }{{"active", colors.ActiveColor}, {"progress", colors.InProgressColor}, {"complete", colors.CompletedColor}, {"someday", colors.SomedayColor}, {"event", colors.EventsColor}} {
		a, b := themeColor(v.color)
		fmt.Fprintf(&light, ".%s{color:%s}", v.class, a)
		fmt.Fprintf(&dark, ".%s{color:%s}", v.class, b)
	}
	return light.String() + "@media(prefers-color-scheme:dark){" + dark.String() + "}"
}
