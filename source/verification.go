package main

import (
	"fmt"
	"strings"
)

type verificationCell struct{ text, link string }
type verificationSection struct{ id, title, detail, back string }
type verificationDocument struct {
	en             qualityText
	title, subject string
	sections       []verificationSection
	head           []string
	rows           [][]verificationCell
	rowIDs         []string
	notes          []verificationSection
}

var verificationKinds = map[string][2]string{
	"plan":       {"تست‌پلن", "Test plan"},
	"scenarios":  {"سناریوهای تست", "Test scenarios"},
	"acceptance": {"معیارهای پذیرش", "Acceptance criteria"},
	"rtm":        {"ماتریس ردیابی نیازمندی‌ها (RTM)", "Requirements Traceability Matrix (RTM)"},
	"impact":     {"ارزیابی اثر تغییرات", "Change impact assessment"},
	"decision":   {"جدول تصمیم قواعد کسب‌وکار", "Business rule decision table"},
}

func (d *verificationDocument) section(title, detail string) {
	d.sections = append(d.sections, verificationSection{title: title, detail: detail})
}
func (d *verificationDocument) row(id string, cells ...verificationCell) {
	d.rowIDs = append(d.rowIDs, id)
	d.rows = append(d.rows, cells)
}
func (d *verificationDocument) linked(id, label, detail, back string) verificationCell {
	d.notes = append(d.notes, verificationSection{id: id, title: label, detail: detail, back: back})
	return verificationCell{label, id}
}
func vcell(s string) verificationCell { return verificationCell{text: s} }

type verificationRequirement struct {
	id, title, source, condition, outcome string
	service                               int
	rule                                  bool
	checks                                []qualityCase
}

func verificationOperation(s map[string]any) string {
	c := anyMap(s["effectiveContract"])
	return strings.TrimSpace(pstr(c, "method") + " " + pstr(c, "endpoint"))
}
func verificationServiceName(s map[string]any) string {
	return firstScopeValue(pstr(s, "businessName", "technicalName"), verificationOperation(s))
}

func verificationMatches(record, service map[string]any) bool {
	for _, ref := range []string{pstr(service, "serviceId"), verificationOperation(service)} {
		if ref != "" && (pstr(record, "serviceRef", "serviceId", "targetRef", "operation") == ref || containsRef(record["serviceRefs"], ref)) {
			return true
		}
	}
	return false
}

// Build links from saved references. Generated checks are designs, with execution left unrecorded.
func verificationRequirements(a map[string]any, indices []int, en qualityText) []verificationRequirement {
	all := asSlice(a["services"])
	rules := asSlice(a["businessRules"])
	var out []verificationRequirement
	for _, i := range indices {
		s := anyMap(all[i])
		op := firstScopeValue(verificationOperation(s), verificationServiceName(s))
		rawChecks := qualityCases(a, s, en)
		used := make([]bool, len(rawChecks))
		add := func(prefix string, position int, title, source string, rule map[string]any, match func(qualityCase) bool) {
			id := fmt.Sprintf("R_%s_%d_%d", prefix, i+1, position)
			r := verificationRequirement{id: id, title: title, source: source, service: i}
			if rule != nil {
				r.rule = true
				r.condition = pstr(rule, "condition")
				r.outcome = pstr(rule, "expectedResult", "outcome")
			}
			for j, c := range rawChecks {
				if !used[j] && match(c) {
					used[j] = true
					r.checks = append(r.checks, c)
				}
			}
			out = append(out, r)
		}
		if len(asSlice(s["responseFields"])) > 0 {
			add("RESP", 1, en.pick("ساختار پاسخ سرویس", "Service response schema"), op, nil, func(c qualityCase) bool {
				return c.name == en.pick("ساختار پاسخ", "Response schema")
			})
		}
		for j, item := range documentedInputFields(s) {
			f := anyMap(item)
			name := firstScopeValue(pstr(f, "path", "fieldPath"), reportFieldName(f))
			if name == "" {
				continue
			}
			source := strings.TrimSpace(op + " · " + name)
			if evidence := pstr(f, "evidenceSource"); evidence != "" {
				source += " · " + evidence
			}
			add("IN", j+1, en.pick("ورودی ", "Input ")+name, source, nil, func(c qualityCase) bool {
				return !strings.EqualFold(pstr(f, "evidenceSource"), "API_DOC_ONLY") && c.evidence == op+" · "+name
			})
		}
		for j, item := range rules {
			r := anyMap(item)
			statement := docMeaningful(pstr(r, "statement", "description"))
			if !verificationMatches(r, s) || statement == "" {
				continue
			}
			name := firstScopeValue(pstr(r, "title", "name"), statement)
			source := strings.TrimSpace(pstr(r, "ruleId") + " · " + statement)
			add("RULE", j+1, name, source, r, func(c qualityCase) bool {
				return pstr(r, "condition") != "" && pstr(r, "expectedResult", "outcome") != "" && c.evidence == op+" · "+statement
			})
			entry := &out[len(out)-1]
			if entry.condition != "" && entry.outcome != "" && len(entry.checks) == 0 {
				entry.checks = []qualityCase{{name: name, given: entry.condition, when: en.pick("عملیات ثبت‌شدهٔ سرویس اجرا شود.", "Execute the recorded service operation."), then: entry.outcome, evidence: entry.source}}
			}
		}
		for j, item := range asSlice(a["requirements"]) {
			requirement := anyMap(item)
			if !verificationMatches(requirement, s) {
				continue
			}
			description := pstr(requirement, "statement", "description", "requirement", "title")
			if description == "" {
				continue
			}
			ref := pstr(requirement, "requirementId", "id")
			add("REQ", j+1, description, strings.TrimSpace(ref+" · "+pstr(requirement, "source", "evidence")), nil, func(_ qualityCase) bool { return false })
			out[len(out)-1].outcome = pstr(requirement, "acceptanceCriteria", "acceptanceCriterion")
		}
		if verifiedSuccess := pstr(anyMap(s["effectiveContract"]), "successStatus", "successStatusCode", "responseStatusCode"); verifiedSuccess != "" {
			add("OK", 1, en.pick("پاسخ موفق مستند", "Documented successful response"), op+" · "+verifiedSuccess, nil, func(_ qualityCase) bool { return false })
			out[len(out)-1].checks = []qualityCase{{name: en.pick("پاسخ موفق", "Successful response"), given: en.pick("دادهٔ معتبر ثبت‌شده آماده است.", "Documented valid input is available."), when: en.pick("درخواست مطابق قرارداد ارسال شود.", "Send a request conforming to the contract."), then: en.pick("وضعیت پاسخ با مقدار مستند تطبیق دارد ", "Response status matches the documented value ") + verifiedSuccess, evidence: op + " · " + verifiedSuccess}}
		}
		for j, c := range rawChecks {
			if used[j] || j == 0 {
				continue
			}
			// A recorded scenario or a generated check without a resolved requirement stays visible as a gap.
			out = append(out, verificationRequirement{id: fmt.Sprintf("R_GAP_%d_%d", i+1, j+1), title: c.name, source: c.evidence, service: i, checks: []qualityCase{c}})
		}
	}
	if len(indices) == len(all) {
		for j, item := range asSlice(a["scenarios"]) {
			scenario := anyMap(item)
			matched := false
			for _, svc := range all {
				s := anyMap(svc)
				if verificationMatches(scenario, s) {
					matched = true
					break
				}
				for _, step := range asSlice(scenario["steps"]) {
					if verificationMatches(anyMap(step), s) {
						matched = true
						break
					}
				}
				if matched {
					break
				}
			}
			if matched {
				continue
			}
			title := pstr(scenario, "documentedScenarioTitle", "name", "title")
			if title == "" {
				continue
			}
			var steps []string
			for _, step := range asSlice(scenario["steps"]) {
				if s := pstr(anyMap(step), "action", "description", "text"); s != "" {
					steps = append(steps, s)
				}
			}
			source := strings.TrimSpace(pstr(scenario, "scenarioId") + " · " + title)
			out = append(out, verificationRequirement{id: fmt.Sprintf("R_GAP_UNLINKED_%d", j+1), title: title, source: source, service: -1, checks: []qualityCase{{name: title, given: pstr(scenario, "preconditions"), when: strings.Join(steps, " → "), then: pstr(scenario, "successEnd", "failureEnd", "postconditions"), evidence: source}}})
		}
		for j, item := range rules {
			r := anyMap(item)
			matched := false
			for _, svc := range all {
				if verificationMatches(r, anyMap(svc)) {
					matched = true
					break
				}
			}
			if matched {
				continue
			}
			statement := docMeaningful(pstr(r, "statement", "description"))
			if statement == "" {
				continue
			}
			out = append(out, verificationRequirement{id: fmt.Sprintf("R_UNLINKED_%d", j+1), title: firstScopeValue(pstr(r, "title", "name"), statement), source: strings.TrimSpace(pstr(r, "ruleId") + " · " + statement), condition: pstr(r, "condition"), outcome: pstr(r, "expectedResult", "outcome"), rule: true, service: -1})
		}
	}
	return out
}

func newVerificationDocument(a map[string]any, indices []int, kind, gap string, en qualityText) verificationDocument {
	title := verificationKinds[kind]
	d := verificationDocument{en: en, title: en.pick(title[0], title[1]), subject: pstr(a, "documentTitle", "sourceUseCaseTitle", "businessName")}
	loc := en.pick
	missing := loc("ثبت نشده", "Not recorded")
	all := asSlice(a["services"])
	var scope []string
	for _, i := range indices {
		s := anyMap(all[i])
		scope = append(scope, firstScopeValue(verificationServiceName(s), missing))
	}
	d.section(loc("دامنهٔ سند", "Document scope"), strings.Join(scope, " · "))
	d.section(loc("مبنای شواهد و وضعیت سند", "Evidence and document status"), loc("این سند از نسخهٔ ذخیره‌شدهٔ تحلیل ساخته شده است. سناریوها طراحی آزمون‌اند. نتیجهٔ اجرا، اولویت و تأیید ذی‌نفع فقط با شاهد ثبت‌شده معتبرند.", "This document uses the saved analysis revision. Scenarios are test designs. Execution results, priority and stakeholder approval require recorded evidence."))
	if revision := pstr(a, "verificationRevision"); revision != "" {
		d.section(loc("نسخه و منابع", "Revision and sources"), revision)
	}
	requirements := verificationRequirements(a, indices, en)
	switch kind {
	case "plan":
		d.section(loc("هدف و موارد خارج از دامنه", "Objective and exclusions"), loc("بررسی قرارداد و رفتارهای مستند سرویس‌های انتخابی. دامنهٔ آزمون کارایی، امنیت و سرویس‌های جانبی باید جداگانه تأیید شود.", "Verify recorded contracts and behavior of selected services. Confirm the scope of performance, security and external dependencies separately."))
		d.section(loc("محیط، داده و مسئولیت‌ها", "Environment, data and responsibilities"), loc("قبل از اجرا محیط، نسخهٔ ساخت، دسترسی، مسئول اجرا و مسئول پذیرش را تعیین کنید. دادهٔ تست باید کنترل‌شده و بازتولیدپذیر باشد.", "Before execution, establish environment, build, access, test owner and acceptance owner. Use controlled, reproducible test data."))
		d.section(loc("رویکرد، ریسک و ترتیب اجرا", "Approach, risks and schedule"), loc("موارد آزمون را بر اساس ریسک تأییدشده اولویت‌بندی کنید. ابتدا مسیرهای حیاتی و سپس موارد منفی و مرزی مستند اجرا شوند. زمان‌بندی و اولویت‌ها نیازمند تأییدند.", "Prioritize cases by reviewed risk. Execute critical paths first, followed by evidenced negative and boundary cases. Confirm the schedule and priorities."))
		d.section(loc("معیار شروع", "Entry criteria"), loc("نسخهٔ قرارداد و دامنه تأیید شده باشد و محیط و دادهٔ تست در دسترس باشند.", "Approve contract baseline and scope. Confirm availability of environment and test data."))
		d.section(loc("توقف و ازسرگیری", "Suspension and resumption"), loc("در صورت اختلال محیط یا نامعتبر شدن دادهٔ آزمون، اجرا را متوقف و دلیل را ثبت کنید. بعد از بازیابی، پیش‌شرط‌ها را دوباره بررسی کنید.", "Suspend execution if the environment or test data becomes invalid. Record the reason and recheck prerequisites before resuming."))
		d.section(loc("اقلام تحویلی آزمون", "Test deliverables"), loc("فهرست موارد آزمون، شواهد اجرا، گزارش نقص‌ها و تصمیم پذیرش با نسخهٔ قرارداد قابل ردیابی باشند.", "Retain test cases, execution evidence, defect reports and approval decisions with the contract baseline."))
		d.section(loc("معیار خروج، گزارش و پذیرش", "Exit criteria, reporting and approval"), loc("نتیجهٔ آزمون‌های در دامنه، شواهد و نقص‌ها ثبت شود. دربارهٔ موارد باز و شکاف‌ها تصمیم‌گیری و پذیرش توسط مسئول مجاز ثبت شود.", "Record results, evidence and defects for in-scope cases. Triage gaps and open items, and record approval by the accountable owner."))
		d.section(loc("مرجع ساختار", "Structure reference"), "ISO/IEC/IEEE 29119-3:2021")
	case "scenarios":
		d.section(loc("راهنمای اجرا", "Execution instructions"), loc("دادهٔ ورودی و پیش‌شرط‌ها را از شاهد همان مورد تعیین کنید. نتیجهٔ واقعی را هنگام اجرا ثبت کنید.", "Derive concrete data and prerequisites from the cited evidence. Record actual results during execution."))
		d.head = []string{loc("آزمون", "Case"), loc("سرویس و نیازمندی", "Service and requirement"), loc("پیش‌شرط و دادهٔ تست", "Precondition and data"), loc("مراحل", "Steps"), loc("نتیجهٔ مورد انتظار", "Expected result"), loc("شاهد", "Evidence"), loc("وضعیت و اولویت", "Status and priority")}
	case "acceptance":
		d.section(loc("روش پذیرش", "Acceptance method"), loc("هر شرط را با مشاهدهٔ خروجی یا بررسی شواهد همان آزمون بسنجید. نتیجه و تأیید باید جداگانه ثبت شوند.", "Evaluate each condition by observing output or inspecting the linked test evidence. Record the outcome and approval separately."))
		d.head = []string{loc("معیار", "Criterion"), loc("سرویس و نیازمندی", "Service and requirement"), loc("شرط قابل بررسی", "Verifiable condition"), loc("انتظار و شاهد پذیرش", "Expectation and evidence"), loc("وضعیت", "Status")}
	case "rtm":
		d.section(loc("خواندن ماتریس", "Reading the matrix"), loc("برای مشاهدهٔ جزئیات روی خانهٔ پیونددار بزنید و به همان ردیف برگردید. «دارای طراحی آزمون» به معنی قبولی یا اجرا نیست.", "Follow a linked cell to its detail and back to the same row. Designed coverage does not indicate execution or a pass."))
		d.head = []string{loc("نیازمندی", "Requirement"), loc("منبع و شاهد", "Source evidence"), loc("سرویس", "Service"), loc("پذیرش", "Acceptance"), loc("سناریوی تست", "Test scenarios"), loc("پوشش", "Coverage")}
	case "decision":
		d.section(loc("ضابطهٔ استخراج", "Derivation rules"), loc("هر ردیف یک قاعدهٔ ثبت‌شده است. ترکیبی که در منبع تعریف نشده، با علامت نیازمند تکمیل مشخص می‌شود.", "Each row represents a recorded rule. Combinations missing from the source remain open for clarification."))
		d.head = []string{loc("قاعده", "Rule"), loc("سرویس", "Service"), loc("شرط ثبت‌شده", "Recorded condition"), loc("اقدام یا نتیجهٔ ثبت‌شده", "Recorded action or outcome"), loc("شاهد", "Evidence"), loc("وضعیت", "Status")}
	case "impact":
		d.section(loc("روش ارزیابی", "Impact method"), loc("مغایرت‌های ذخیره‌شده و تغییرات قابل تطبیق Swagger مبنا هستند. موارد زیر نامزد بازبینی‌اند و اثر تأییدشده نیازمند بررسی است.", "The assessment uses saved discrepancies and matched Swagger changes. Listed work products are review candidates pending confirmation."))
		d.head = []string{loc("تغییر یا مغایرت", "Change or discrepancy"), loc("سرویس", "Service"), loc("مقدار مبنا", "Baseline"), loc("مقدار مقایسه", "Comparison"), loc("موارد نیازمند بازبینی", "Review candidates")}
	}
	for _, req := range requirements {
		name := missing
		if req.service >= 0 {
			name = firstScopeValue(verificationServiceName(anyMap(all[req.service])), missing)
		}
		unlinked := strings.HasPrefix(req.id, "R_GAP_")
		covered := len(req.checks) > 0 && !unlinked
		switch kind {
		case "plan":
			continue
		case "scenarios", "acceptance":
			if kind == "acceptance" && !covered && req.outcome != "" {
				d.row("AC_"+req.id, vcell("AC_"+req.id+" · "+req.title), vcell(name+" · "+req.id), vcell(firstScopeValue(req.condition, loc("شرط نیازمند تکمیل", "Condition needs clarification"))), vcell(req.outcome+" · "+req.source), vcell(loc("بدون سناریو · نیازمند تأیید", "No test scenario · pending approval")))
			}
			for j, c := range req.checks {
				suffix := fmt.Sprintf("%s_%d", req.id, j+1)
				if kind == "scenarios" {
					status := loc("طراحی اولیه · اجرا و اولویت ثبت نشده", "Draft design · execution and priority unrecorded")
					if unlinked {
						status = loc("نیازمند تعیین مرجع نیازمندی", "Requirement reference needs review")
					}
					d.row("TC_"+suffix, vcell("TC_"+suffix+" · "+c.name), vcell(name+" · "+req.id), vcell(c.given), vcell(c.when), vcell(c.then), vcell(c.evidence), vcell(status))
				} else if covered {
					d.row("AC_"+suffix, vcell("AC_"+suffix+" · "+c.name), vcell(name+" · "+req.id), vcell(c.when), vcell(c.then+" · "+c.evidence), vcell(loc("نیازمند تأیید", "Pending approval")))
				}
			}
		case "rtm":
			if (gap == "uncovered" && (covered || unlinked)) || (gap == "missing-criterion" && (covered || unlinked || req.outcome != "")) || (gap == "missing-test" && (covered || unlinked || req.outcome == "")) || (gap == "unlinked" && !unlinked) {
				continue
			}
			row := "row_" + req.id
			state := loc("شکاف پوشش", "Coverage gap")
			if covered {
				state = loc("دارای طراحی آزمون · اجرا ثبت نشده", "Designed coverage · execution unrecorded")
			}
			if unlinked {
				state = loc("سناریو یا آزمون بدون نیازمندی مرتبط", "Scenario or test without a linked requirement")
			}
			criterion, scenario := vcell(missing), vcell(missing)
			if len(req.checks) > 0 {
				var cases, criteria []string
				for j, c := range req.checks {
					cases = append(cases, fmt.Sprintf("TC_%s_%d · %s — %s", req.id, j+1, c.name, c.when))
					criteria = append(criteria, fmt.Sprintf("AC_%s_%d · %s", req.id, j+1, c.then))
				}
				scenario = d.linked("tc_"+req.id, fmt.Sprintf("%s (%d)", loc("سناریوها", "Scenarios"), len(cases)), strings.Join(cases, "\n"), row)
				if covered {
					criterion = d.linked("ac_"+req.id, fmt.Sprintf("%s (%d)", loc("معیارها", "Criteria"), len(criteria)), strings.Join(criteria, "\n"), row)
				}
			} else if req.outcome != "" {
				criterion = d.linked("ac_"+req.id, loc("انتظار ثبت‌شده", "Recorded expectation"), req.outcome, row)
			}
			service := vcell(name)
			if req.service >= 0 {
				service = d.linked("svc_"+req.id, name, verificationOperation(anyMap(all[req.service])), row)
			}
			d.row(row, d.linked("req-"+req.id, req.title, req.id+" · "+req.source, row), d.linked("src_"+req.id, loc("مشاهدهٔ شاهد", "View evidence"), req.source, row), service, criterion, scenario, d.linked("cov_"+req.id, state, loc("وضعیت بر اساس ارتباط‌های ثبت‌شده و طراحی آزمون محاسبه شده است.", "Status is based on saved links and test design."), row))
		case "decision":
			if !req.rule {
				continue
			}
			state := loc("نیازمند بازبینی", "Pending review")
			if req.condition == "" || req.outcome == "" {
				state = loc("شرط یا نتیجه ناقص است", "Condition or outcome missing")
			}
			d.row(req.id, vcell(req.title), vcell(name), vcell(firstScopeValue(req.condition, missing)), vcell(firstScopeValue(req.outcome, missing)), vcell(req.source), vcell(state))
		}
	}
	if kind == "plan" {
		d.head = []string{loc("سرویس", "Service"), loc("شواهد پوشش", "Coverage evidence"), loc("معیار خروج هر سرویس", "Service exit gate")}
		for _, i := range indices {
			var designed, gaps int
			for _, req := range requirements {
				if req.service != i {
					continue
				}
				if len(req.checks) > 0 && !strings.HasPrefix(req.id, "R_GAP_") {
					designed += len(req.checks)
				} else {
					gaps++
				}
			}
			d.row("", vcell(verificationServiceName(anyMap(all[i]))), vcell(fmt.Sprintf("%s: %d · %s: %d", loc("آزمون طراحی‌شده", "Designed cases"), designed, loc("موارد نیازمند بررسی پوشش", "Coverage review items"), gaps)), vcell(loc("شواهد اجرا و تصمیم دربارهٔ شکاف‌ها ثبت شود.", "Record execution evidence and disposition of coverage gaps.")))
		}
	}
	if kind == "impact" {
		d.addImpact(a, indices, requirements)
	}
	return d
}

func (d *verificationDocument) addImpact(a map[string]any, indices []int, requirements []verificationRequirement) {
	loc := d.en.pick
	all := asSlice(a["services"])
	for _, kind := range []string{"conflicts", "verificationSwaggerChanges"} {
		for _, item := range asSlice(a[kind]) {
			change := anyMap(item)
			for _, i := range indices {
				s := anyMap(all[i])
				if !verificationMatches(change, s) {
					continue
				}
				var linked []string
				for _, req := range requirements {
					if req.service != i {
						continue
					}
					linked = append(linked, req.id)
					for j := range req.checks {
						linked = append(linked, fmt.Sprintf("TC_%s_%d", req.id, j+1))
						if !strings.HasPrefix(req.id, "R_GAP_") {
							linked = append(linked, fmt.Sprintf("AC_%s_%d", req.id, j+1))
						}
					}
				}
				d.row("", vcell(pstr(change, "category", "kind", "title")), vcell(verificationServiceName(s)), vcell(pstr(change, "apiDocValue", "before")), vcell(pstr(change, "swaggerValue", "after")), vcell(firstScopeValue(strings.Join(linked, " · "), loc("پیوند ثبت نشده", "No recorded links"))))
			}
		}
	}
}

// Compare the saved analysis baseline with the active version using the existing
// Swagger comparator. Only matching operations can be reported as affected.
func (a *App) addVerificationSwaggerImpact(doc *verificationDocument, run AnalysisRun, active SwaggerVersion, indices []int) {
	loc := doc.en.pick
	if active.ID == 0 {
		doc.section(loc("مقایسهٔ Swagger", "Swagger comparison"), loc("Swagger فعال برای مقایسه ثبت نشده است.", "No active Swagger is recorded for comparison."))
		return
	}
	result, err := a.swaggerImpactForRun(run, active)
	if err != nil {
		doc.section(loc("مقایسهٔ Swagger", "Swagger comparison"), loc("نسخهٔ مبنا یا فایل مقایسه در دسترس نبود. اثر تغییرات Swagger تأیید نشده است.", "The baseline or comparison file was unavailable. Swagger change impact is unverified."))
		return
	}
	changes, _ := result["affected"].([]EndpointChange)
	baseline := fmt.Sprintf("%s · v%v", pstr(result, "baselineFilename"), result["baselineVersion"])
	comparison := fmt.Sprintf("%s · v%v", pstr(result, "activeFilename"), result["activeVersion"])
	doc.section(loc("مقایسهٔ Swagger", "Swagger comparison"), baseline+" → "+comparison)
	analysis := make(map[string]any, len(run.Analysis)+1)
	for k, v := range run.Analysis {
		analysis[k] = v
	}
	delete(analysis, "conflicts")
	for _, change := range changes {
		op := change.Method + " " + change.Endpoint
		category := change.Kind + " · " + op
		if change.Explanation != "" && !doc.en {
			category += " · " + change.Explanation
		}
		analysis["verificationSwaggerChanges"] = append(asSlice(analysis["verificationSwaggerChanges"]), map[string]any{"operation": op, "category": category, "before": baseline, "after": comparison})
	}
	doc.addImpact(analysis, indices, verificationRequirements(analysis, indices, doc.en))
}
