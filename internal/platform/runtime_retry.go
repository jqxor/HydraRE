package platform

import (
	"time"

	"hydrare/internal/localtime"
)

// queueRetry schedules an automatic retry with bounded exponential backoff.
// A retrying module stays queued (never paused/blocked); only an explicit user
// pause or cancel can stop it.
func queueRetry(entry *QueueEntry, reason string) time.Duration {
	if entry.RetryCount < 0 {
		entry.RetryCount = 0
	}
	entry.RetryCount++
	delay := 5 * time.Second
	for i := 1; i < entry.RetryCount && delay < 2*time.Minute; i++ {
		delay *= 2
	}
	if delay > 2*time.Minute {
		delay = 2 * time.Minute
	}
	entry.Status = "queued"
	entry.RetryAt = localtime.StampAt(time.Now().Add(delay))
	entry.DispatchReason = reason
	entry.UpdatedAt = now()
	return delay
}

func clearQueueRetry(entry *QueueEntry) {
	entry.RetryCount = 0
	entry.RetryAt = ""
}

func queueRetryPending(entry QueueEntry) bool {
	return entry.RetryAt != "" && localtime.After(entry.RetryAt, localtime.Stamp())
}
