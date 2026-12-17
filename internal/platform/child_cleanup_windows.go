package platform

import "time"

// Windows terminates the owned job as a unit.
func childCleanup(Observation) func(time.Time) { return nil }
