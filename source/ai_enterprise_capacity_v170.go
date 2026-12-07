package main

// Enterprise controls are scoped by PAA user. Quotas are intentionally stricter
// than the current provider allowance and never pool different user tokens.
import (
	"errors"
	"sync"
	"time"
)

const enterpriseContextLimit = 1000000 // combined prompt + completion, per company AI team
const enterpriseMaxParallel = 3
const enterpriseRequestsPerMinute = 100 // margin below provider's current 110 RPM

var enterpriseThrottle = struct {
	sync.Mutex
	seen  map[int][]time.Time
	slots map[int]chan struct{}
}{seen: map[int][]time.Time{}, slots: map[int]chan struct{}{}}

func enterpriseEnter(userID int) (func(), error) {
	if userID <= 0 {
		return nil, errors.New("شناسه کاربر اتصال سازمانی معتبر نیست")
	}
	enterpriseThrottle.Lock()
	slot := enterpriseThrottle.slots[userID]
	if slot == nil {
		slot = make(chan struct{}, enterpriseMaxParallel)
		enterpriseThrottle.slots[userID] = slot
	}
	enterpriseThrottle.Unlock()
	select {
	case slot <- struct{}{}:
	case <-time.After(15 * time.Second):
		return nil, errors.New("ظرفیت اجرای هم‌زمان مدل سازمانی تکمیل است؛ مجدداً تلاش کنید")
	}
	release := func() { <-slot }
	enterpriseThrottle.Lock()
	now := time.Now()
	cutoff := now.Add(-time.Minute)
	recent := enterpriseThrottle.seen[userID][:0]
	for _, t := range enterpriseThrottle.seen[userID] {
		if t.After(cutoff) {
			recent = append(recent, t)
		}
	}
	if len(recent) >= enterpriseRequestsPerMinute {
		enterpriseThrottle.seen[userID] = recent
		enterpriseThrottle.Unlock()
		release()
		return nil, errors.New("سقف داخلی درخواست سازمانی برای این کاربر موقتاً تکمیل شده است؛ یک دقیقه بعد تلاش کنید")
	}
	enterpriseThrottle.seen[userID] = append(recent, now)
	enterpriseThrottle.Unlock()
	return release, nil
}
