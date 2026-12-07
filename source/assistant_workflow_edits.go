package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type assistantAnalysisChange struct {
	RunID      int                          `json:"runId"`
	Revision   string                       `json:"revision"`
	Operations []assistantAnalysisOperation `json:"operations"`
}

type assistantAnalysisOperation struct {
	Operation         string         `json:"operation"` // add, edit, delete
	ServiceID         string         `json:"serviceId"`
	Group             string         `json:"group"` // service, requestFields, responseFields
	Field             string         `json:"field"`
	Value             map[string]any `json:"value"`
	RemoveReferences  bool           `json:"removeReferences,omitempty"`
	SeparateParameter bool           `json:"separateParameter,omitempty"`
}

var assistantFieldName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.\[\]-]{0,159}$`)
var assistantHTTPMethods = map[string]bool{"GET": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true, "HEAD": true, "OPTIONS": true, "TRACE": true}

func assistantNamedIndex(rows []any, key, name string) (int, error) {
	index := -1
	for i, row := range rows {
		if !strings.EqualFold(pstr(anyMap(row), key), name) {
			continue
		}
		if index >= 0 {
			return -1, errors.New("بیش از یک مورد با این نام وجود دارد. مسیر دقیق فیلد یا سرویس را مشخص کنید")
		}
		index = i
	}
	return index, nil
}

func assistantServiceTitle(service map[string]any) string {
	return pstr(service, "businessName", "name", "technicalName", "serviceId")
}

func assistantDocumentedField(values, old map[string]any, input bool) (map[string]any, error) {
	field := assistantClone(old)
	if field == nil {
		field = map[string]any{}
	}
	contract := anyMap(field["effectiveContract"])
	if contract == nil {
		contract = map[string]any{}
	}
	for key, value := range values {
		switch key {
		case "technicalName", "businessLabel", "description", "dataType", "format", "location":
			s, ok := value.(string)
			if !ok || len(s) > 2000 {
				return nil, errors.New("مقدار فیلد متنی معتبر نیست")
			}
			s = strings.TrimSpace(s)
			switch key {
			case "dataType", "format", "location":
				contract[key] = s
				if key == "location" {
					field["location"] = s
				}
			default:
				field[key] = s
			}
		case "required":
			flag, ok := value.(bool)
			if !ok {
				return nil, errors.New("اجباری یا اختیاری بودن باید مشخص باشد")
			}
			contract[key] = flag
		default:
			return nil, fmt.Errorf("ویژگی فیلد «%s» برای این عملیات معتبر نیست", key)
		}
	}
	if !assistantFieldName.MatchString(pstr(field, "technicalName")) || (old == nil && (pstr(field, "businessLabel") == "" || pstr(contract, "dataType") == "")) {
		return nil, errors.New("نام فنی، عنوان فارسی و نوع دادهٔ فیلد جدید را مشخص کنید")
	}
	if old == nil && input {
		loc := pstr(contract, "location")
		if (loc != "query" && loc != "path" && loc != "body" && loc != "header" && loc != "cookie") || contract["required"] == nil {
			return nil, errors.New("محل پارامتر ورودی و اجباری یا اختیاری بودن آن را مشخص کنید")
		}
	}
	if pstr(contract, "location") == "path" && contract["required"] != true {
		return nil, errors.New("پارامتر مسیر باید اجباری باشد")
	}
	field["effectiveContract"] = contract
	field["assistantDocumentEdit"] = true
	return field, nil
}

func assistantApplyAnalysisOperation(model map[string]any, op assistantAnalysisOperation, english bool) (string, error) {
	services := asSlice(model["services"])
	index, err := assistantNamedIndex(services, "serviceId", op.ServiceID)
	if err != nil {
		return "", err
	}
	if op.Group == "service" && op.Operation == "add" {
		name := strings.TrimSpace(pstr(op.Value, "businessName"))
		method := strings.ToUpper(pstr(op.Value, "method"))
		endpoint := strings.TrimSpace(pstr(op.Value, "endpoint"))
		if name == "" || !assistantHTTPMethods[method] || !strings.HasPrefix(endpoint, "/") || strings.HasPrefix(endpoint, "//") || strings.ContainsAny(endpoint, " ?#\r\n\t") {
			return "", errors.New("برای خدمت جدید، نام و متد HTTP و مسیر دقیق را مشخص کنید")
		}
		for _, row := range services {
			contract := anyMap(anyMap(row)["effectiveContract"])
			if strings.EqualFold(method, pstr(contract, "method")) && endpoint == pstr(contract, "endpoint") {
				return "", errors.New("این متد و مسیر در تحلیل وجود دارد. همان سرویس را برای ویرایش انتخاب کنید")
			}
		}
		id := "SRV-" + assistantID()[:12]
		fields := map[string][]any{"requestFields": {}, "responseFields": {}}
		for group := range fields {
			if raw, exists := op.Value[group]; exists {
				items, ok := raw.([]any)
				if !ok || len(items) > 50 {
					return "", errors.New("ساختار پارامترهای خدمت جدید معتبر نیست")
				}
				for _, item := range items {
					field, e := assistantDocumentedField(anyMap(item), nil, group == "requestFields")
					if e != nil {
						return "", e
					}
					i, e := assistantNamedIndex(fields[group], "technicalName", pstr(field, "technicalName"))
					if e != nil || i >= 0 {
						return "", errors.New("نام فنی فیلد تکراری است")
					}
					fields[group] = append(fields[group], field)
				}
			}
		}
		model["services"] = append(services, map[string]any{"serviceId": id, "businessName": name, "purpose": pstr(op.Value, "purpose"), "effectiveContract": map[string]any{"method": method, "endpoint": endpoint}, "requestFields": fields["requestFields"], "responseFields": fields["responseFields"], "sourceValidationStatus": "PENDING_SWAGGER_VERIFICATION", "assistantDocumentEdit": true})
		if english {
			return "Add service to documentation: " + name + " (" + method + " " + endpoint + ")", nil
		}
		return "افزودن سرویس به مستند: " + name + " (" + method + " " + endpoint + ")", nil
	}
	if op.ServiceID == "" || index < 0 {
		return "", errors.New("سرویس در نسخهٔ فعلی تحلیل پیدا نشد. ابتدا فهرست سرویس‌ها را بخوانید")
	}
	service := anyMap(services[index])
	title := assistantServiceTitle(service)
	if op.Group == "service" {
		switch op.Operation {
		case "edit":
			for key, value := range op.Value {
				if key != "businessName" && key != "purpose" && key != "description" {
					return "", errors.New("برای این ویرایش عنوان یا توضیح سرویس را مشخص کنید. تغییر مسیر یا متد مستلزم تطبیق دوباره با سوئگر است")
				}
				text, ok := value.(string)
				if !ok || len(text) > 2000 || (key == "businessName" && strings.TrimSpace(text) == "") {
					return "", errors.New("عنوان یا توضیح سرویس معتبر نیست")
				}
				service[key] = text
				if key == "businessName" {
					service["assistantTitleEdited"] = true
				}
			}
			if english {
				return "Edit documented service: " + title, nil
			}
			return "ویرایش سرویس در مستند: " + title, nil
		case "delete":
			refs := assistantServiceReferences(model, op.ServiceID, op.RemoveReferences)
			if len(refs) > 0 && !op.RemoveReferences {
				return "", fmt.Errorf("سرویس %s در %s استفاده می‌شود. ابتدا دربارهٔ حذف ارجاع‌ها تصمیم بگیرید", title, strings.Join(refs, "، "))
			}
			model["services"] = append(services[:index], services[index+1:]...)
			summary := "حذف سرویس از مستند: " + title
			if len(refs) > 0 {
				summary += "؛ حذف سطرهای وابسته در " + strings.Join(refs, "، ")
			}
			if english {
				summary = "Remove documented service: " + title
				if len(refs) > 0 {
					summary += " and remove its linked rows"
				}
			}
			return summary, nil
		}
	}
	if op.Group != "requestFields" && op.Group != "responseFields" {
		return "", errors.New("گروه پارامتر باید ورودی یا خروجی باشد")
	}
	groupTitle := "ورودی"
	if op.Group == "responseFields" {
		groupTitle = "خروجی"
	}
	rows := asSlice(service[op.Group])
	fieldIndex, err := assistantNamedIndex(rows, "technicalName", op.Field)
	if err != nil {
		return "", err
	}
	var verb string
	switch op.Operation {
	case "add", "edit":
		var old map[string]any
		verb = "افزودن"
		if op.Operation == "edit" {
			if fieldIndex < 0 {
				return "", errors.New("فیلد برای ویرایش پیدا نشد")
			}
			old = anyMap(rows[fieldIndex])
			verb = "ویرایش"
		}
		field, e := assistantDocumentedField(op.Value, old, op.Group == "requestFields")
		if e != nil {
			return "", e
		}
		newName := pstr(field, "technicalName")
		other, e := assistantNamedIndex(rows, "technicalName", newName)
		if e != nil || (other >= 0 && (old == nil || other != fieldIndex)) {
			return "", errors.New("فیلدی با همین نام وجود دارد. اگر فیلد دیگری مثل identifier همان مفهوم را دارد، نسبت آن را پیش از اصلاح مشخص کنید")
		}
		if old == nil && !op.SeparateParameter && (strings.EqualFold(newName, "ID") || strings.EqualFold(newName, "identifier")) {
			alias := "identifier"
			if strings.EqualFold(newName, "identifier") {
				alias = "ID"
			}
			for _, existing := range rows {
				if strings.EqualFold(pstr(anyMap(existing), "technicalName"), alias) {
					return "", fmt.Errorf("پارامتر «%s» وجود دارد. روشن کنید آیا باید همان فیلد تغییر نام پیدا کند یا «%s» جدا اضافه شود", alias, newName)
				}
			}
		}
		op.Field = newName
		if old == nil {
			rows = append(rows, field)
		} else {
			rows[fieldIndex] = field
		}
	case "delete":
		if fieldIndex < 0 {
			return "", errors.New("فیلد برای حذف پیدا نشد")
		}
		verb = "حذف"
		rows = append(rows[:fieldIndex], rows[fieldIndex+1:]...)
	default:
		return "", errors.New("عملیات فیلد باید افزودن، ویرایش یا حذف باشد")
	}
	service[op.Group] = rows
	summary := fmt.Sprintf("%s فیلد %s «%s» در %s", verb, groupTitle, op.Field, title)
	if op.SeparateParameter && op.Operation == "add" {
		summary += "؛ پارامتر جداگانه و مستقل از فیلد موجود"
	}
	if english {
		verb := map[string]string{"add": "Add", "edit": "Edit", "delete": "Remove"}[op.Operation]
		group := "input"
		if op.Group == "responseFields" {
			group = "output"
		}
		summary = fmt.Sprintf("%s %s field %q in %s", verb, group, op.Field, title)
		if op.SeparateParameter && op.Operation == "add" {
			summary += " as a separate parameter"
		}
	}
	return summary, nil
}

func assistantServiceReferences(model map[string]any, serviceID string, remove bool) []string {
	labels := map[string]string{"scenarios": "سناریوها", "businessRules": "قواعد کسب‌وکار", "uiFields": "فیلدهای رابط", "fieldMappings": "نگاشت‌ها", "dependencies": "وابستگی‌ها", "conflicts": "مغایرت‌ها", "aggregateCandidates": "پیشنهادهای تجمیع", "enums": "فهرست مقادیر", "configs": "کانفیگ‌ها", "traceability": "ردیابی"}
	var refs []string
	quoted, _ := json.Marshal(serviceID)
	pattern := regexp.MustCompile(regexp.QuoteMeta(strings.TrimSuffix(string(quoted), "\"")) + `["./:]`)
	for _, group := range []string{"scenarios", "businessRules", "uiFields", "fieldMappings", "dependencies", "conflicts", "aggregateCandidates", "enums", "configs", "traceability"} {
		rows := asSlice(model[group])
		keep := make([]any, 0, len(rows))
		for _, row := range rows {
			data, _ := json.Marshal(row)
			if !pattern.Match(data) {
				keep = append(keep, row)
			}
		}
		if len(keep) != len(rows) {
			refs = append(refs, labels[group])
			if remove {
				model[group] = keep
			}
		}
	}
	return refs
}

func (a *App) assistantStageAnalysisChange(j *assistantJob, change assistantAnalysisChange) (string, error) {
	if len(change.Operations) == 0 || len(change.Operations) > 12 {
		return "", errors.New("یک تا دوازده تغییر مشخص برای یک تحلیل انتخاب کنید")
	}
	u, ok := a.store.authenticateWorkspaceToken(j.token, false)
	if !ok || !a.assistantScopeCurrent(j.token, j.user) || u.Role == "VIEWER" {
		return "", errors.New("این حساب در فضای فعلی مجوز اصلاح تحلیل را ندارد")
	}
	raw, err := a.assistantReadResource(u, "analysis", strconv.Itoa(change.RunID))
	if err != nil {
		return "", err
	}
	resource := raw.(map[string]any)
	before := anyMap(resource["analysis"])
	if len(before) == 0 || pstr(resource, "status") == "RUNNING" || pstr(resource, "status") == "QUEUED" {
		return "", errors.New("برای اصلاح، یک تحلیل دارای خروجی و خارج از صف اجرا انتخاب کنید")
	}
	if change.Revision == "" || change.Revision != pstr(resource, "revision") {
		return "", errors.New("نسخهٔ تحلیل تغییر کرده است. جزئیات همان سرویس را دوباره بخوانید")
	}
	candidate := assistantClone(before)
	lines := []string{}
	for _, op := range change.Operations {
		line, e := assistantApplyAnalysisOperation(candidate, op, j.locale == "en")
		if e != nil {
			return "", e
		}
		lines = append(lines, line)
	}
	if assistantFingerprint(candidate) == change.Revision {
		return "", errors.New("خروجی پیشنهادی با نسخهٔ فعلی یکسان است")
	}
	summary := strings.Join(lines, "\n")
	preview := make([]string, 0, len(change.Operations))
	for _, op := range change.Operations {
		if len(op.Value) > 0 {
			b, _ := json.MarshalIndent(op.Value, "", "  ")
			preview = append(preview, string(b))
		}
	}
	if len(strings.Join(preview, "\n")) > 16<<10 {
		return "", errors.New("جزئیات بیش از اندازهٔ قابل بازبینی است. تغییرها را در چند درخواست کوچک‌تر ثبت کنید")
	}
	j.addProposal(assistantProposal{ID: assistantID(), RunID: change.RunID, Base: change.Revision, Summary: summary, Preview: strings.Join(preview, "\n"), Candidate: candidate, Before: before})
	return j.replyText("پیشنهاد تغییر مستند آماده است. جزئیات را در کارت زیر بررسی و در صورت تأیید اعمال کنید.", "Review the proposed documentation change below and confirm to apply it."), nil
}
