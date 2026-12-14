package main

// Read-only evidence tools; no filesystem, BFF mutation, shell or Git actions.
import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

func aiToolCatalog() []any {
	return []any{
		map[string]any{"type": "function", "function": map[string]any{"name": "get_service_contract", "description": "Read the Swagger-effective method, path and field names of a specific analysis service.", "parameters": map[string]any{"type": "object", "properties": map[string]any{"serviceId": map[string]any{"type": "string"}}, "required": []string{"serviceId"}}}},
		map[string]any{"type": "function", "function": map[string]any{"name": "get_business_rules", "description": "Read approved or extracted rules for a service; do not invent missing rules.", "parameters": map[string]any{"type": "object", "properties": map[string]any{"serviceId": map[string]any{"type": "string"}}, "required": []string{"serviceId"}}}},
		map[string]any{"type": "function", "function": map[string]any{"name": "get_enum_definitions", "description": "Read enums known to the analysis, limited to a specific field.", "parameters": map[string]any{"type": "object", "properties": map[string]any{"fieldName": map[string]any{"type": "string"}}, "required": []string{"fieldName"}}}},
	}
}
func aiExecuteReadOnlyTool(analysis map[string]any, name string, args map[string]any) any {
	switch name {
	case "get_service_contract":
		for _, v := range asSlice(analysis["services"]) {
			s := anyMap(v)
			if pstr(s, "serviceId") == pstr(args, "serviceId") {
				fields := func(side string) []map[string]string {
					result := []map[string]string{}
					for _, x := range asSlice(s[side]) {
						f := anyMap(x)
						result = append(result, map[string]string{"technicalName": pstr(f, "technicalName"), "businessLabel": pstr(f, "businessLabel"), "dataType": pstr(anyMap(f["effectiveContract"]), "dataType")})
					}
					return result
				}
				return map[string]any{"name": pstr(s, "businessName"), "effectiveContract": s["effectiveContract"], "requestFields": fields("requestFields"), "responseFields": fields("responseFields")}
			}
		}
	case "get_business_rules":
		out := []any{}
		for _, x := range asSlice(analysis["businessRules"]) {
			r := anyMap(x)
			if containsRef(r["serviceRefs"], pstr(args, "serviceId")) {
				out = append(out, map[string]any{"statement": pstr(r, "statement"), "condition": pstr(r, "condition")})
			}
			if len(out) >= 40 {
				break
			}
		}
		return out
	case "get_enum_definitions":
		out := []any{}
		field := strings.ToLower(pstr(args, "fieldName"))
		for _, x := range asSlice(analysis["enums"]) {
			en := anyMap(x)
			for _, ref := range stringSlice(en["fieldRefs"]) {
				if strings.EqualFold(ref, field) || strings.HasSuffix(strings.ToLower(ref), "."+field) {
					out = append(out, en)
					break
				}
			}
		}
		return out
	}
	return map[string]any{"error": "tool unavailable or reference missing"}
}
func enterpriseToolDialogue(token, model, question string, analysis map[string]any) (string, error) {
	_, key, cfg, ok := decodeEnterpriseToken(token)
	if !ok {
		return "", errors.New("اجرای ابزار صرفاً با اتصال سازمانی مجاز است")
	}
	messages := []any{map[string]any{"role": "system", "content": "Answer only from approved read-only analysis tools. Cite field/service names in your answer. Never invent banking rules. Tool access cannot change data."}, map[string]any{"role": "user", "content": question}}
	for step := 0; step < 3; step++ {
		payload := map[string]any{"model": model, "messages": messages, "tools": aiToolCatalog(), "tool_choice": "auto", "stream": false}
		// Tool selection uses complete JSON messages; ordinary answer streaming remains user controlled.
		applyEnterpriseSettings(payload, cfg, 4096, false)
		raw, _ := json.Marshal(payload)
		release, err := enterpriseEnter(cfg.UserID)
		if err != nil {
			return "", err
		}
		endpoint, err := enterpriseConfiguredEndpoint()
		if err != nil {
			release()
			return "", err
		}
		req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(raw))
		if err != nil {
			release()
			return "", err
		}
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("x-request-id", "paa-tools-"+randomToken(12))
		req.Header.Set("x-session-id", cfg.SessionID)
		req.Header.Set("x-user-id", fmt.Sprint(cfg.UserID))
		timeout := cfg.Timeout
		if timeout < 60 || timeout > 300 {
			timeout = 300
		}
		client := &http.Client{Timeout: time.Duration(timeout) * time.Second}
		resp, err := client.Do(req)
		if err != nil {
			release()
			return "", err
		}
		b, readErr := io.ReadAll(io.LimitReader(resp.Body, 3<<20))
		resp.Body.Close()
		release()
		if readErr != nil {
			return "", readErr
		}
		if resp.StatusCode/100 != 2 {
			return "", fmt.Errorf("سرویس ابزار سازمانی خطای HTTP %d برگرداند", resp.StatusCode)
		}
		var response struct {
			Choices []struct {
				FinishReason string `json:"finish_reason"`
				Message      struct {
					Role      string `json:"role"`
					Content   string `json:"content"`
					ToolCalls []struct {
						ID       string `json:"id"`
						Type     string `json:"type"`
						Function struct {
							Name      string `json:"name"`
							Arguments string `json:"arguments"`
						} `json:"function"`
					} `json:"tool_calls"`
				} `json:"message"`
			} `json:"choices"`
		}
		if err = json.Unmarshal(b, &response); err != nil || len(response.Choices) == 0 {
			return "", errors.New("پاسخ ابزار سازمانی نامعتبر است")
		}
		if response.Choices[0].FinishReason == "length" {
			return "", incompleteAIError{reason: "max_output_tokens"}
		}
		msg := response.Choices[0].Message
		if len(msg.ToolCalls) == 0 {
			if strings.TrimSpace(msg.Content) == "" {
				return "", errors.New("پاسخ مدل بدون متن یا ابزار بود")
			}
			return msg.Content, nil
		}
		if len(msg.ToolCalls) > 4 {
			return "", errors.New("تعداد فراخوانی ابزار از حد مجاز بیشتر است")
		}
		messages = append(messages, map[string]any{"role": "assistant", "content": msg.Content, "tool_calls": msg.ToolCalls})
		for _, tool := range msg.ToolCalls {
			args := map[string]any{}
			if len(tool.Function.Arguments) > 2048 || json.Unmarshal([]byte(tool.Function.Arguments), &args) != nil {
				return "", errors.New("آرگومان فراخوانی ابزار نامعتبر است")
			}
			result := aiExecuteReadOnlyTool(analysis, tool.Function.Name, args)
			txt, _ := json.Marshal(result)
			if len(txt) > 16000 {
				txt = txt[:16000]
			}
			messages = append(messages, map[string]any{"role": "tool", "tool_call_id": tool.ID, "name": tool.Function.Name, "content": string(txt)})
		}
	}
	return "", errors.New("حداکثر دور مجاز ابزارها تکمیل شد")
}
func (a *App) handleAnalysisAITools(w http.ResponseWriter, r *http.Request, u *User) {
	var in struct {
		RunID    int    `json:"runId"`
		Question string `json:"question"`
	}
	if decodeJSON(r, &in) != nil || in.RunID <= 0 || len([]rune(in.Question)) < 5 || len(in.Question) > 3000 {
		jsonError(w, 400, "تحلیل و پرسش معتبر الزامی‌اند")
		return
	}
	a.store.mu.RLock()
	run := a.store.runByIDLocked(in.RunID)
	if run == nil || run.Analysis == nil || !a.store.hasTeamAccessLocked(u.ID, u.Role, run.TeamID) {
		a.store.mu.RUnlock()
		jsonError(w, 404, "تحلیل یافت نشد")
		return
	}
	analysis := run.Analysis
	a.store.mu.RUnlock()
	tok, model, err := dsAITransport(a, u.ID, "tools-"+randomToken(8), false)
	if err != nil {
		jsonError(w, 422, err.Error())
		return
	}
	answer, err := enterpriseToolDialogue(tok, model, in.Question, analysis)
	if err != nil {
		jsonError(w, 502, "پرسش ابزارمحور تکمیل نشد: "+err.Error())
		return
	}
	jsonWrite(w, 200, map[string]any{"answer": answer, "model": model, "readOnly": true})
}
