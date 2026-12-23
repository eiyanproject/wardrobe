// Package outfit holds the rules that suggest what to wear. It reads neither
// the database nor the clock, so the same question always has the same answer.
package outfit

import "time"

// MomentAt names the time of day and the season, in t's own time zone and for
// the northern hemisphere.
func MomentAt(t time.Time) (timeOfDay, season string) {
	switch h := t.Hour(); {
	case h >= 5 && h < 11:
		timeOfDay = "morning"
	case h >= 11 && h < 17:
		timeOfDay = "day"
	default:
		timeOfDay = "evening"
	}
	return timeOfDay, []string{"winter", "spring", "summer", "autumn"}[int(t.Month())%12/3]
}
