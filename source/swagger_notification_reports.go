package main

import (
	"net/http"
	"sort"
	"strconv"
	"time"
)

type swaggerReportPoint struct {
	id, source int
	at         time.Time
	kind       string
	limited    bool
}

type swaggerReportRow struct {
	SourceID     int    `json:"sourceId"`
	Name         string `json:"name"`
	Outages      int    `json:"outages"`
	Seconds      int64  `json:"seconds"`
	Restorations int    `json:"restorations"`
	Unresolved   bool   `json:"unresolved"`
	Updates      int    `json:"updates"`
	Limited      int    `json:"limited"`
}

func summarizeSwaggerNotifications(rows map[int]*swaggerReportRow, active map[int]bool, points []swaggerReportPoint, kind string, from, to time.Time) {
	sort.Slice(points, func(i, j int) bool {
		if points[i].at.Equal(points[j].at) {
			return points[i].id < points[j].id
		}
		return points[i].at.Before(points[j].at)
	})
	opened := map[int]time.Time{}
	durations := map[int]time.Duration{}
	recoveredLater := map[int]bool{}
	for _, point := range points {
		if !point.at.Before(to) {
			if kind == "availability" && point.kind == swaggerRecoveredEvent {
				recoveredLater[point.source] = true
			}
			continue
		}
		inRange := !point.at.Before(from)
		row := rows[point.source]
		if kind == "changes" {
			if inRange && point.limited {
				row.Limited++
			} else if inRange {
				row.Updates++
			}
			continue
		}
		switch point.kind {
		case swaggerUnavailableEvent:
			if _, exists := opened[point.source]; !exists {
				opened[point.source] = point.at
				if inRange {
					row.Outages++
				}
			}
		case swaggerRecoveredEvent:
			if start, exists := opened[point.source]; exists {
				if point.at.After(from) {
					durations[point.source] += point.at.Sub(laterSwaggerReportTime(from, start))
				}
				delete(opened, point.source)
			}
			if inRange {
				row.Restorations++
			}
		}
	}
	for id, start := range opened {
		rows[id].Unresolved = true
		if active[id] || recoveredLater[id] {
			durations[id] += to.Sub(laterSwaggerReportTime(from, start))
		}
	}
	for id, duration := range durations {
		rows[id].Seconds = int64(duration / time.Second)
	}
}

func laterSwaggerReportTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func (a *App) swaggerNotificationReport(w http.ResponseWriter, r *http.Request, u *User) {
	query := r.URL.Query()
	team, _ := strconv.Atoi(query.Get("teamId"))
	sourceFilter := 0
	var err error
	if value := query.Get("sourceId"); value != "" {
		sourceFilter, err = strconv.Atoi(value)
		if err != nil || sourceFilter <= 0 {
			jsonError(w, 400, "منبع گزارش معتبر نیست.")
			return
		}
	}
	kind := query.Get("kind")
	from, fromErr := time.Parse(time.RFC3339, query.Get("from"))
	to, toErr := time.Parse(time.RFC3339, query.Get("to"))
	if team <= 0 || fromErr != nil || toErr != nil || !to.After(from) || (kind != "availability" && kind != "changes") {
		jsonError(w, 400, "تیم، نوع گزارش و بازهٔ زمانی معتبر را انتخاب کنید.")
		return
	}
	if now := time.Now(); now.Before(to) {
		to = now
	}
	if !to.After(from) {
		jsonError(w, 400, "ابتدای بازه باید قبل از زمان فعلی باشد.")
		return
	}

	a.store.mu.RLock()
	if !a.store.workspaceTeamAllowedLocked(u, team) || (u.WorkspaceMode == "team" && u.WorkspaceTeamID != team) {
		a.store.mu.RUnlock()
		jsonError(w, 403, "به گزارش این تیم دسترسی ندارید.")
		return
	}
	rows := map[int]*swaggerReportRow{}
	active := map[int]bool{}
	for _, source := range a.store.state.SwaggerMonitorSources {
		if source.TeamID == team && (sourceFilter == 0 || source.ID == sourceFilter) {
			rows[source.ID] = &swaggerReportRow{SourceID: source.ID, Name: source.Name}
			active[source.ID] = source.Enabled && !source.Archived
		}
	}
	if sourceFilter != 0 && rows[sourceFilter] == nil {
		a.store.mu.RUnlock()
		jsonError(w, 404, "منبع گزارش در این تیم پیدا نشد.")
		return
	}
	points := []swaggerReportPoint{}
	for _, event := range a.store.state.SwaggerMonitorEvents {
		if event.TeamID != team || rows[event.SourceID] == nil || (kind == "availability") != event.availabilityEvent() {
			continue
		}
		at, parseErr := time.Parse(time.RFC3339Nano, event.CreatedAt)
		if parseErr != nil || (kind == "changes" && (at.Before(from) || !at.Before(to))) {
			continue
		}
		points = append(points, swaggerReportPoint{event.ID, event.SourceID, at, event.Kind, event.comparisonStatus() != "VERIFIED"})
	}
	a.store.mu.RUnlock()

	summarizeSwaggerNotifications(rows, active, points, kind, from, to)
	result := make([]*swaggerReportRow, 0, len(rows))
	for _, row := range rows {
		result = append(result, row)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].SourceID < result[j].SourceID })
	jsonWrite(w, 200, map[string]any{"kind": kind, "from": from, "to": to, "sources": result})
}
