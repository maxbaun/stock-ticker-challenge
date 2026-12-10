package health

import "time"

type Metrics interface {
	CheckPassed(name string, duration time.Duration)
	CheckFailed(name string, duration time.Duration)
}
