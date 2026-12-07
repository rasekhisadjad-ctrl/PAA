package main

import "time"

func elapsedBetween(start, end string) int64 {
	from, e1 := time.Parse(time.RFC3339, start)
	to, e2 := time.Parse(time.RFC3339, end)
	if e1 != nil || e2 != nil || to.Before(from) {
		return 0
	}
	return int64(to.Sub(from) / time.Second)
}

func (r AnalysisRun) processingSeconds() int64 {
	if r.ProcessingSeconds > 0 || r.Status == "RUNNING" || r.Status == "QUEUED" {
		return r.ProcessingSeconds
	}
	return elapsedBetween(r.StartedAt, r.CompletedAt)
}

func (r *AnalysisRun) finishProcessing(now string) {
	r.ProcessingSeconds += elapsedBetween(r.StartedAt, now)
}
