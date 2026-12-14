package main

import "math"

const enterpriseDefaultMaxTokens = 8500

// These are PAA's conservative policy bounds, not provider capacity claims.
func validEnterpriseQuality(max int, temperature *float64, profile string) bool {
	if max < 256 || max > 16000 || temperature == nil || math.IsNaN(*temperature) || math.IsInf(*temperature, 0) || *temperature < 0 || *temperature > 1 {
		return false
	}
	switch profile {
	case "", "balanced", "fast", "thorough", "custom":
		return true
	}
	return false
}

func applyEnterpriseSettings(body map[string]any, cfg enterpriseCallConfig, stageMax int, streaming bool) {
	ceiling := cfg.MaxTokens
	if ceiling < 256 || ceiling > 16000 {
		ceiling = enterpriseDefaultMaxTokens
	}
	if stageMax > 0 && stageMax < ceiling {
		ceiling = stageMax
	}
	body["max_tokens"] = ceiling
	body["enable_thinking"] = cfg.Thinking
	body["reasoning_effort"] = cfg.Reasoning
	if cfg.Reasoning == "" {
		body["reasoning_effort"] = "medium"
	}
	temperature := 0.1
	if cfg.Temperature != nil && !math.IsNaN(*cfg.Temperature) && !math.IsInf(*cfg.Temperature, 0) && *cfg.Temperature >= 0 && *cfg.Temperature <= 1 {
		temperature = *cfg.Temperature
	}
	body["temperature"] = temperature
	body["n"] = 1
	body["stream"] = streaming && cfg.Streaming
	if streaming && cfg.Streaming {
		body["stream_options"] = map[string]any{"include_usage": true}
	}
}
