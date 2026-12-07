package main

import "time"

type swaggerNotificationSession struct {
	firstID int
	created time.Time
}

// The cursor is taken under the same lock as event creation, so a change
// between login and the first browser poll is delivered exactly once per tab.
func (s *Store) swaggerNotificationSessionLocked(token string, userID int) swaggerNotificationSession {
	for _, login := range s.state.Sessions {
		if login.Token != token || login.UserID != userID {
			continue
		}
		created, _ := time.Parse(time.RFC3339Nano, login.CreatedAt)
		return swaggerNotificationSession{firstID: login.FirstSwaggerEventID, created: created}
	}
	return swaggerNotificationSession{}
}

func (scope swaggerNotificationSession) contains(event SwaggerMonitorEvent) bool {
	if scope.firstID > 0 {
		return event.ID >= scope.firstID
	}
	// Older sessions have only a timestamp. Treat an event at that same
	// timestamp as historical because their ordering cannot be established.
	at, err := time.Parse(time.RFC3339Nano, event.CreatedAt)
	return err == nil && !scope.created.IsZero() && at.After(scope.created)
}

func (a *App) swaggerNotificationEventLocked(scope swaggerNotificationSession, event SwaggerMonitorEvent, latest map[int]bool) bool {
	if !scope.contains(event) {
		return false
	}
	if !event.availabilityEvent() {
		return true
	}
	if latest[event.SourceID] || !a.freshSwaggerAvailabilityLocked(event) {
		return false
	}
	latest[event.SourceID] = true
	return true
}
