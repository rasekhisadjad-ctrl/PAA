package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEndToEndSampleAnalysisAndExports(t *testing.T) {
	docx := os.Getenv("PAA_SAMPLE_DOCX")
	swagger := os.Getenv("PAA_SAMPLE_SWAGGER")
	if docx == "" || swagger == "" {
		t.Skip("sample paths not configured")
	}

	text, err := extractDOCXText(docx)
	if err != nil {
		t.Fatal(err)
	}
	docs := detectDocServices(text)
	if len(docs) < 5 {
		t.Fatalf("expected >=5 API Doc services, got %d", len(docs))
	}
	snap, err := parseSwaggerFile(swagger)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Endpoints) < 5 {
		t.Fatalf("expected >=5 Swagger endpoints, got %d", len(snap.Endpoints))
	}
	services, conflicts := reconcileServices(docs, snap)
	if len(services) < 5 {
		t.Fatalf("expected >=5 reconciled services, got %d", len(services))
	}

	base := map[string]any{
		"analysisModelVersion": "1.5-test", "services": services, "conflicts": conflicts,
		"scenarios": []any{}, "uiFields": []any{}, "businessRules": []any{}, "fieldMappings": []any{}, "transformations": []any{}, "dependencies": []any{}, "aggregateCandidates": []any{}, "traceability": []any{},
	}
	sem := map[string]any{
		"serviceEnrichments": []any{
			map[string]any{"serviceRef": "SRV-001", "businessName": "اعلام تحویل کارت", "purpose": "ثبت تحویل کارت فیزیکی", "swaggerEffectiveContract": map[string]any{"method": "POST", "endpoint": "/card/physical-cards/deliver-physical-card", "operationId": "deliverPhysicalCard"}, "requestFields": []any{map[string]any{"technicalName": "physicalCardId", "businessLabel": "شناسه فیزیکی کارت", "roles": []any{"REQUEST_FIELD", "CONTEXT_FIELD"}, "effectiveContract": map[string]any{"dataType": "integer", "format": "int64", "required": true}}}, "responseFields": []any{}},
			map[string]any{"serviceRef": "SRV-002", "businessName": "مشاهده امضای مشتری", "purpose": "بازیابی امضای مشتری", "swaggerEffectiveContract": map[string]any{"method": "GET", "endpoint": "/customer/signature", "operationId": "getCustomerSignatures"}, "requestFields": []any{map[string]any{"technicalName": "customerNumber", "businessLabel": "شماره مشتری", "roles": []any{"REQUEST_FIELD", "CROSS_SERVICE_FIELD"}, "effectiveContract": map[string]any{"dataType": "string", "required": true}}}, "responseFields": []any{map[string]any{"technicalName": "index", "businessLabel": "شناسه امضا", "roles": []any{"RESPONSE_FIELD"}, "effectiveContract": map[string]any{"dataType": "integer", "format": "int64", "required": false}}, map[string]any{"technicalName": "image", "businessLabel": "تصویر امضا", "roles": []any{"RESPONSE_FIELD"}, "effectiveContract": map[string]any{"dataType": "array", "format": "byte", "required": false}}}},
			map[string]any{"serviceRef": "SRV-003", "businessName": "مشاهده دارنده کارت با شماره مشتری", "purpose": "بازیابی اطلاعات مشتری با شماره مشتری", "swaggerEffectiveContract": map[string]any{"method": "GET", "endpoint": "/card/card-holder/by-customerNumber", "operationId": "getCardHolderByCustomerNumber"}, "requestFields": []any{map[string]any{"technicalName": "customerNumber", "businessLabel": "شماره مشتری", "roles": []any{"REQUEST_FIELD"}, "effectiveContract": map[string]any{"dataType": "string", "required": true}}}, "responseFields": []any{map[string]any{"technicalName": "customerNumber", "businessLabel": "شماره مشتری", "roles": []any{"RESPONSE_FIELD"}, "effectiveContract": map[string]any{"dataType": "string"}}, map[string]any{"technicalName": "nationalId", "businessLabel": "کد ملی", "roles": []any{"RESPONSE_FIELD"}, "effectiveContract": map[string]any{"dataType": "string"}}, map[string]any{"technicalName": "fullName", "businessLabel": "نام مشتری", "roles": []any{"RESPONSE_FIELD"}, "effectiveContract": map[string]any{"dataType": "string"}}}},
			map[string]any{"serviceRef": "SRV-004", "businessName": "مشاهده دارنده کارت با کد ملی", "purpose": "بازیابی اطلاعات مشتری با کد ملی", "swaggerEffectiveContract": map[string]any{"method": "GET", "endpoint": "/card/card-holder/by-nationalId", "operationId": "getCardHolderByNationalId"}, "requestFields": []any{map[string]any{"technicalName": "nationalId", "businessLabel": "کد ملی", "roles": []any{"REQUEST_FIELD"}, "effectiveContract": map[string]any{"dataType": "string", "required": true}}}, "responseFields": []any{map[string]any{"technicalName": "customerNumber", "businessLabel": "شماره مشتری", "roles": []any{"RESPONSE_FIELD"}, "effectiveContract": map[string]any{"dataType": "string"}}, map[string]any{"technicalName": "fullName", "businessLabel": "نام مشتری", "roles": []any{"RESPONSE_FIELD"}, "effectiveContract": map[string]any{"dataType": "string"}}}},
			map[string]any{"serviceRef": "SRV-005", "businessName": "کارت‌های تحویل‌نشده", "purpose": "بازیابی کارت‌های تحویل‌نشده مشتری", "swaggerEffectiveContract": map[string]any{"method": "GET", "endpoint": "/card/not-deliver-cards", "operationId": "getNotDeliveredCustomerCardsByCustomerNumberAndProviderType"}, "requestFields": []any{map[string]any{"technicalName": "providerType", "businessLabel": "نوع سرویس‌دهنده", "roles": []any{"REQUEST_FIELD"}, "effectiveContract": map[string]any{"dataType": "integer", "format": "int32", "required": true}}, map[string]any{"technicalName": "customerNumber", "businessLabel": "شماره مشتری", "roles": []any{"REQUEST_FIELD"}, "effectiveContract": map[string]any{"dataType": "string", "required": true}}}, "responseFields": []any{map[string]any{"technicalName": "cardPAN", "businessLabel": "شماره کارت", "roles": []any{"RESPONSE_FIELD"}, "effectiveContract": map[string]any{"dataType": "string"}}, map[string]any{"technicalName": "depositNumber", "businessLabel": "شماره سپرده", "roles": []any{"RESPONSE_FIELD"}, "effectiveContract": map[string]any{"dataType": "string"}}, map[string]any{"technicalName": "currentPhysicalCardId", "businessLabel": "شناسه فیزیکی جاری کارت", "roles": []any{"RESPONSE_FIELD", "CROSS_SERVICE_FIELD"}, "effectiveContract": map[string]any{"dataType": "integer", "format": "int64"}}}},
		},
		"scenarios": []any{map[string]any{"name": "جست‌وجوی مشتری", "description": "شناسایی مشتری بر اساس کد ملی یا شماره مشتری و بازیابی کارت‌های تحویل‌نشده.", "serviceRefs": []any{"SRV-001", "SRV-002", "SRV-005"}, "alternativeInputFieldRefs": []any{"nationalId", "customerNumber"}, "constraints": []any{map[string]any{"type": "AT_LEAST_ONE", "fieldRefs": []any{"nationalId", "customerNumber"}, "minProvided": 1, "message": "حداقل یکی از کد ملی یا شماره مشتری باید وارد شود."}}, "confidence": 0.98}},
		"uiFields": []any{
			map[string]any{"technicalName": "providerType", "businessLabel": "نوع سرویس‌دهنده", "roles": []any{"UI_INPUT", "CONTEXT_FIELD", "CROSS_SERVICE_FIELD"}, "controlType": "SELECT", "visible": true, "editable": true, "enabled": true, "defaultValue": 0, "confidence": 0.97},
			map[string]any{"technicalName": "nationalId", "businessLabel": "کد ملی", "roles": []any{"UI_INPUT", "CONTEXT_FIELD"}, "controlType": "TEXT", "visible": true, "editable": true, "enabled": true, "confidence": 0.98},
			map[string]any{"technicalName": "customerNumber", "businessLabel": "شماره مشتری", "roles": []any{"UI_INPUT", "CONTEXT_FIELD", "CROSS_SERVICE_FIELD"}, "controlType": "TEXT", "visible": true, "editable": true, "enabled": true, "confidence": 0.99},
			map[string]any{"technicalName": "customerName", "businessLabel": "نام مشتری", "roles": []any{"UI_DISPLAY_ONLY", "DERIVED_FIELD"}, "controlType": "DISPLAY", "visible": true, "editable": false, "enabled": true, "confidence": 0.95},
			map[string]any{"technicalName": "cardPAN", "businessLabel": "شماره کارت", "roles": []any{"UI_INPUT", "CONTEXT_FIELD"}, "controlType": "SELECT", "visible": true, "editable": true, "enabled": true, "confidence": 0.98},
		},
		"businessRules": []any{
			map[string]any{"ruleType": "VALIDATION", "statement": "حداقل یکی از فیلدهای کد ملی یا شماره مشتری باید مقدار داشته باشد.", "status": "CONFIRMED", "confidence": 0.99},
			map[string]any{"ruleType": "CONFIG", "statement": "نمایش نوع سرویس‌دهنده تابع تنظیم Show_Provider_Type_On_Ui_Support است و در حالت عدم نمایش مقدار پیش‌فرض 0 استفاده می‌شود.", "status": "INFERRED", "confidence": 0.93},
			map[string]any{"ruleType": "UI", "statement": "با انتخاب شماره کارت، اطلاعات وابسته کارت در فرم به‌روزرسانی می‌شود.", "status": "INFERRED", "confidence": 0.91},
		},
		"fieldMappings": []any{
			map[string]any{"source": map[string]any{"serviceRef": "SRV-005", "fieldRef": "currentPhysicalCardId"}, "target": map[string]any{"serviceRef": "SRV-001", "fieldRef": "physicalCardId"}, "mappingType": "SEMANTIC", "confidence": 0.98, "decision": "AUTO_ACCEPTED"},
			map[string]any{"source": map[string]any{"serviceRef": "SRV-003", "fieldRef": "fullName"}, "target": map[string]any{"uiModelRef": "UI-MAIN", "fieldRef": "customerName"}, "mappingType": "SEMANTIC", "confidence": 0.95, "decision": "AUTO_ACCEPTED"},
		},
		"transformations": []any{},
		"dependencies": []any{
			map[string]any{"from": map[string]any{"serviceRef": "SRV-002", "fieldRef": "customerNumber"}, "to": map[string]any{"serviceRef": "SRV-005", "fieldRef": "customerNumber"}, "type": "DATA_FLOW", "confidence": 0.97},
			map[string]any{"from": map[string]any{"serviceRef": "SRV-005", "fieldRef": "currentPhysicalCardId"}, "to": map[string]any{"serviceRef": "SRV-001", "fieldRef": "physicalCardId"}, "type": "DATA_FLOW", "confidence": 0.99},
		},
		"aggregateCandidates": []any{map[string]any{"name": "CardDeliveryContextAggregate", "reason": []any{"چند سرویس برای آماده‌سازی یک Context رابط کاربری فراخوانی می‌شوند.", "داده مشتری بین فراخوانی‌ها مشترک است."}, "serviceRefs": []any{"SRV-002", "SRV-003", "SRV-005"}, "requestFieldRefs": []any{"providerType", "customerNumber", "nationalId"}, "responseFieldRefs": []any{"customerNumber", "nationalId", "customerName", "cards"}, "confidence": 0.94, "status": "CANDIDATE"}},
		"traceability": []any{
			map[string]any{"statement": "فیلد currentPhysicalCardId منبع physicalCardId در درخواست تحویل است.", "classification": "INFERENCE", "confidence": 0.98},
			map[string]any{"statement": "قرارداد فنی مؤثر در اختلاف‌های Endpoint و Type از Swagger انتخاب می‌شود.", "classification": "DECISION", "confidence": 1.0},
		},
	}
	applyServiceEnrichments(base, sem)
	mergeSemantic(base, sem, 99)
	base["analysisSummary"] = summaryFromAnalysis(base)
	out := os.Getenv("PAA_QA_OUT")
	if out == "" {
		out = t.TempDir()
	} else {
		_ = os.MkdirAll(out, 0755)
	}
	if err := renderDocumentation(base, out); err != nil {
		t.Fatal(err)
	}
	if err := renderAllExports(base, out, 99); err != nil {
		t.Fatal(err)
	}
	for _, ext := range []string{"html", "docx"} {
		p := filepath.Join(out, documentationBaseName(99)+"."+ext)
		st, err := os.Stat(p)
		if err != nil {
			t.Fatalf("missing %s: %v", ext, err)
		}
		if st.Size() < 1000 {
			t.Fatalf("%s too small: %d", ext, st.Size())
		}
	}
}
