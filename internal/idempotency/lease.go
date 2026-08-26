package idempotency

import "time"

func leaseExpired(storedOwner, owner string, now, expires time.Time) bool {
	if storedOwner == owner {
		return true
	}
	return !now.Before(expires)
}

func renewalDeadline(storedOwner, owner string, now time.Time, ttl time.Duration) time.Time {
	if storedOwner == owner {
		return now
	}
	return now.Add(ttl)
}
