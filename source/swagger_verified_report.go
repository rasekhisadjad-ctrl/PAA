package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"
)

const swaggerComparisonRevision = 3

func (evt SwaggerMonitorEvent) comparisonStatus() string {
	if evt.ComparisonLimited {
		return "LIMITED"
	}
	if evt.ComparisonRevision == swaggerComparisonRevision {
		return "VERIFIED"
	}
	return "LEGACY_UNVERIFIED"
}

func (evt SwaggerMonitorEvent) comparisonNote() string {
	switch evt.comparisonStatus() {
	case "LIMITED":
		return "پوشش مقایسه کامل نیست. ردیف‌ها تغییرات قابل احراز را نشان می‌دهند. بدنه، نوع محتوا یا سناریوی فاقد تعریف قابل تطبیق در شمارش لحاظ نشده است."
	case "LEGACY_UNVERIFIED":
		return "هر دو نسخهٔ دقیق منبع در دسترس یا قابل تأیید نبودند. ردیف‌های زیر از گزارش ثبت‌شدهٔ قبلی هستند."
	}
	return ""
}

func (a *App) revalidateSwaggerReport(evt SwaggerMonitorEvent) SwaggerMonitorEvent {
	hasSourcePair := evt.FromSourceChecksum != "" && evt.ToSourceChecksum != "" && evt.FromSourceChecksum != evt.ToSourceChecksum
	hasVersionPair := evt.FromVersionID > 0 && evt.ToVersionID > 0 && evt.FromVersionID != evt.ToVersionID
	if evt.ComparisonRevision == swaggerComparisonRevision || evt.SourceID <= 0 || (!hasSourcePair && !hasVersionPair) {
		return evt
	}
	a.swaggerReportMu.Lock()
	defer a.swaggerReportMu.Unlock()
	if cached := a.swaggerVerifiedReport; cached != nil && cached.ID == evt.ID &&
		cached.TeamID == evt.TeamID && cached.SourceID == evt.SourceID &&
		cached.FromVersionID == evt.FromVersionID && cached.ToVersionID == evt.ToVersionID {
		return *cached
	}
	a.store.mu.RLock()
	beforeHash, afterHash := evt.FromSourceChecksum, evt.ToSourceChecksum
	teams := append([]Team(nil), a.store.state.Teams...)
	for _, version := range a.store.state.Swagger {
		if version.TeamID == evt.TeamID {
			switch version.ID {
			case evt.FromVersionID:
				if beforeHash == "" {
					beforeHash = version.Checksum
				}
			case evt.ToVersionID:
				if afterHash == "" {
					afterHash = version.Checksum
				}
			}
		}
	}
	a.store.mu.RUnlock()
	dir := filepath.Join(a.store.DataDir(), "storage", "swagger-monitor", strconv.Itoa(evt.TeamID), strconv.Itoa(evt.SourceID))
	before := swaggerVerifiedSnapshot(dir, beforeHash)
	after := swaggerVerifiedSnapshot(dir, afterHash)
	if before == nil || after == nil {
		return evt
	}
	changes, limited := diffMonitoredSwagger(before, after)
	evt.Changes = changes
	if len(evt.SharedTeamIDs) > 1 {
		evt.Changes = swaggerAnnotateTeamHints(evt.Changes, after, before, teams, evt.SharedTeamIDs)
	}
	operations := make(map[string]bool)
	for _, change := range evt.Changes {
		operations[change.Operation] = true
	}
	impacts := make([]SwaggerMonitorAffectedRun, 0, len(evt.AffectedRuns))
	for _, entry := range evt.AffectedRuns {
		if operations[entry.Service] {
			impacts = append(impacts, entry)
		}
	}
	evt.AffectedRuns = impacts
	evt.ComparisonLimited = limited
	evt.ComparisonRevision = swaggerComparisonRevision
	evt.indexChangeViews()
	a.swaggerVerifiedReport = &evt
	return evt
}

// A team-level version identifies a source snapshot only when its hash also
// resolves to identical content in that source's own directory.
func swaggerVerifiedSnapshot(dir, checksum string) map[string]any {
	digest, err := hex.DecodeString(checksum)
	if err != nil || len(digest) != sha256.Size {
		return nil
	}
	f, err := os.Open(filepath.Join(dir, hex.EncodeToString(digest)+".json"))
	if err != nil {
		return nil
	}
	defer f.Close()
	const maxSize = 20 << 20
	raw, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err != nil || len(raw) > maxSize {
		return nil
	}
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != hex.EncodeToString(digest) {
		return nil
	}
	var doc map[string]any
	if json.Unmarshal(raw, &doc) != nil || doc["paths"] == nil || (doc["openapi"] == nil && doc["swagger"] == nil) {
		return nil
	}
	return doc
}
