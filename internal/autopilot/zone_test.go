package autopilot

import "time"

// Tests are written in Istanbul days; pin the zone so they do not depend on
// the machine's local time zone.
func init() { Zone = time.FixedZone("Europe/Istanbul", 3*3600) }
