package polarui

import (
	"sync/atomic"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/feature/media"
)

// sleepChoices are the lengths a tap on the music page's sleep button goes through, in minutes; after
// the last the timer is off again.
var sleepChoices = []int{15, 30, 45, 60, 90, 120}

// sleepAt is the place in sleepChoices the screen last chose, so the taps go on from it rather than from
// what is left of the time.
var sleepAt atomic.Int32

// nextSleep sets the sleep timer to the next length, or off after the last. With none running it starts
// at the first.
func nextSleep() {
	sleep := media.Get().Sleep()
	next := 0
	if sleep.Left() > 0 {
		next = int(sleepAt.Load()) + 1
	}
	if next >= len(sleepChoices) {
		sleep.Cancel()
		return
	}
	sleepAt.Store(int32(next))
	sleep.Set(time.Duration(sleepChoices[next]) * time.Minute)
}
