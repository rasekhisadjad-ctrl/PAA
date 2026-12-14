package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"time"
)

type semanticTask struct {
	key, instructions    string
	stage, recoveryStage string
	payload              map[string]any
	recovery             func() []map[string]any
	retryDelay           time.Duration
}

func semanticRetryDelay(err error) time.Duration {
	var transient transientAIError
	delay := time.Second
	if errors.As(err, &transient) && transient.retryAfter > delay {
		delay = transient.retryAfter
	}
	if delay > 20*time.Second {
		delay = 20 * time.Second
	}
	return delay
}

func waitSemanticRecovery(delay time.Duration, meters ...*UsageMeter) bool {
	if delay <= 0 {
		return true
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	if meter := pickMeter(meters); meter != nil && meter.ctx != nil {
		select {
		case <-timer.C:
			return true
		case <-meter.ctx.Done():
			return false
		}
	}
	<-timer.C
	return true
}

// The scheduler owns retries. A timeout must not secretly multiply into three
// identical heavy requests before the smaller recovery pass even starts.
func callSemanticOnce(token, model, instructions string, payload map[string]any, key string, base map[string]any, meters ...*UsageMeter) (map[string]any, error) {
	b, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	started := time.Now()
	response, err := callResponsesStreamOnce(token, map[string]any{"model": model, "instructions": instructions, "input": responsesUserInput("INPUT:\n" + string(b)), "max_output_tokens": semanticStageMax(token), "stream": true, "store": false}, meters...)
	var part map[string]any
	if err == nil {
		part, err = extractJSONObject(response)
	}
	stats := anyMap(base["aiSemanticRequestStats"])
	base["aiSemanticRequestStats"] = stats
	item := anyMap(stats[key])
	stats[key] = item
	item["attempts"] = asInt(item["attempts"]) + 1
	item["elapsedMs"] = asInt(item["elapsedMs"]) + int(time.Since(started).Milliseconds())
	item["inputBytes"] = asInt(item["inputBytes"]) + len(b)
	item["lastSucceeded"] = err == nil
	return part, err
}

func recoveryState(base map[string]any, task semanticTask, plan []map[string]any) map[string]any {
	all := anyMap(base["aiSemanticRecoveryCheckpoint"])
	base["aiSemanticRecoveryCheckpoint"] = all
	b, _ := json.Marshal(plan)
	hash := fmt.Sprintf("%x", sha256.Sum256(b))
	state := anyMap(all[task.key])
	if pstr(state, "planHash") != hash {
		state = map[string]any{"planHash": hash, "completed": map[string]any{}}
		all[task.key] = state
	}
	return anyMap(state["completed"])
}

var semanticRootKey = regexp.MustCompile(`^(DOC|SERVICE):[0-9]+$`)

// Never trust persisted maps as an export whitelist, including their keys.
func semanticStatsForLog(base map[string]any) map[string]any {
	out := map[string]any{}
	for key, raw := range anyMap(base["aiSemanticRequestStats"]) {
		if !semanticRootKey.MatchString(key) {
			continue
		}
		item := anyMap(raw)
		out[key] = map[string]any{"attempts": asInt(item["attempts"]), "elapsedMs": asInt(item["elapsedMs"]), "inputBytes": asInt(item["inputBytes"]), "lastSucceeded": asBool(item["lastSucceeded"])}
	}
	return out
}

func semanticStageMax(token string) int {
	if isEnterpriseAITransport(token) {
		return 16000
	}
	return 8500
}
