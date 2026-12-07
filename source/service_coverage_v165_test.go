package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Reproduces a Word source where a short endpoint and headings not starting with
// "سرویس" were previously omitted/replaced by the previous service's title.
func Test165SourceHeadingAndOperationIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "source.docx")
	f, e := os.Create(path)
	if e != nil {
		t.Fatal(e)
	}
	z := zip.NewWriter(f)
	x, e := z.Create("word/document.xml")
	if e != nil {
		t.Fatal(e)
	}
	xml := `<?xml version="1.0"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>
 <w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>سرویس جستجوی پرونده</w:t></w:r></w:p>
 <w:tbl><w:tr><w:tc><w:p><w:r><w:t>آدرس</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>/CMS/rest/facilityAccount</w:t></w:r></w:p></w:tc></w:tr><w:tr><w:tc><w:p/></w:tc><w:tc><w:p><w:r><w:t>GET</w:t></w:r></w:p></w:tc></w:tr></w:tbl>
 <w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>چاپ سند</w:t></w:r></w:p>
 <w:tbl><w:tr><w:tc><w:p><w:r><w:t>آدرس</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>/CMS/rest/creditDocument/report</w:t></w:r></w:p></w:tc></w:tr><w:tr><w:tc><w:p/></w:tc><w:tc><w:p><w:r><w:t>GET</w:t></w:r></w:p></w:tc></w:tr></w:tbl>
 <w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>ابطال پرونده</w:t></w:r></w:p>
 <w:tbl><w:tr><w:tc><w:p><w:r><w:t>آدرس</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>/CMS/rest/facilityAccount</w:t></w:r></w:p></w:tc></w:tr><w:tr><w:tc><w:p/></w:tc><w:tc><w:p><w:r><w:t>DELETE</w:t></w:r></w:p></w:tc></w:tr></w:tbl>
 </w:body></w:document>`
	_, e = x.Write([]byte(xml))
	if e != nil {
		t.Fatal(e)
	}
	if e = z.Close(); e != nil {
		t.Fatal(e)
	}
	if e = f.Close(); e != nil {
		t.Fatal(e)
	}
	text, e := extractAPIDocText(path)
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(text, "/CMS/rest/facilityAccount") {
		t.Fatal("missing endpoint text")
	}
	detected := detectDocServices(text)
	if len(detected) < 2 {
		t.Fatalf("one-segment route not recognized: %+v", detected)
	}
	structured, _, e := inspectSourceDOCX(path)
	if e != nil {
		t.Fatal(e)
	}
	ops := sourceServicesToEndpoints(structured)
	if len(ops) != 3 {
		t.Fatalf("wanted 3 distinct operations, got %+v", ops)
	}
	if ops[0].Method != "GET" || ops[0].BusinessName != "سرویس جستجوی پرونده" {
		t.Fatalf("search missing: %+v", ops[0])
	}
	if ops[1].BusinessName != "چاپ سند" {
		t.Fatalf("non-'سرویس' title inherited: %+v", ops[1])
	}
	if ops[2].Method != "DELETE" {
		t.Fatalf("method on shared path lost: %+v", ops[2])
	}
	snapshot := SwaggerSnapshot{Endpoints: ops}
	services, _ := reconcileServices(append(ops, ops[1]), snapshot)
	if len(services) != 3 {
		t.Fatalf("duplicate operation was not eliminated, got %d", len(services))
	}
	base := map[string]any{"services": []any{}}
	for _, s := range services {
		base["services"] = append(asSlice(base["services"]), s)
	}
	attachSourceEvidence(base, structured, 42)
	ss := asSlice(base["services"])
	for i, title := range []string{"سرویس جستجوی پرونده", "چاپ سند", "ابطال پرونده"} {
		if pstr(anyMap(ss[i]), "businessName") != title {
			t.Fatalf("title %d was contaminated: %q", i, pstr(anyMap(ss[i]), "businessName"))
		}
	}
	c := evaluateServiceCoverage(base, structured)
	if !asBool(c["complete"]) || asInt(c["expected"]) != 3 {
		t.Fatalf("incomplete source coverage %+v", c)
	}
}

func Test165OriginalFacilityManagementDocument(t *testing.T) {
	path := "/mnt/data/CCMS-ManageFacilityAccounts.14050726 (1).docx"
	if _, e := os.Stat(path); e != nil {
		t.Skip("source fixture unavailable")
	}
	doc, e := extractAPIDocText(path)
	if e != nil {
		t.Fatal(e)
	}
	eps := detectDocServices(doc)
	seenPath := false
	for _, e := range eps {
		if normalizeEndpoint(e.Path) == "/facilityaccount" {
			seenPath = true
		}
	}
	if !seenPath {
		t.Fatal("search route /facilityAccount still missing in text-based extraction")
	}
	structured, _, e := inspectSourceDOCX(path)
	if e != nil {
		t.Fatal(e)
	}
	ops := sourceServicesToEndpoints(structured)
	if len(ops) != 17 {
		t.Fatalf("expected 17 business operations (Enum helper excluded), got %d", len(ops))
	}
	want := map[string]string{"/facilityAccount": "سرویس جستجو مدیریت پرونده تسهیلاتی", "/creditDocument/report": "چاپ سند", "/creditDocument/information": "مشاهده سند", "/creditBranch/lightInfo": "دریافت لیست شعب"}
	for _, e := range ops {
		for route, title := range want {
			if strings.EqualFold(normalizeEndpoint(e.Path), normalizeEndpoint(route)) && e.BusinessName != title {
				t.Fatalf("title %s: got %q", route, e.BusinessName)
			}
		}
	}
	for route := range want {
		found := false
		for _, e := range ops {
			if normalizeEndpoint(e.Path) == normalizeEndpoint(route) {
				found = true
			}
		}
		if !found {
			t.Errorf("document service %s lost", route)
		}
	}
	base := map[string]any{"services": []any{}}
	snapshot := SwaggerSnapshot{Endpoints: ops}
	svcs, _ := reconcileServices(ops, snapshot)
	for _, s := range svcs {
		base["services"] = append(asSlice(base["services"]), s)
	}
	attachSourceEvidence(base, structured, 1)
	if got := evaluateServiceCoverage(base, structured); !asBool(got["complete"]) {
		t.Fatalf("coverage incomplete: %+v", got)
	}
	dir := t.TempDir()
	if err := renderDocumentation(base, dir); err != nil {
		t.Fatal(err)
	}
	list, e := os.ReadDir(dir)
	if e != nil {
		t.Fatal(e)
	}
	if len(list) != 18 {
		t.Fatalf("expected 17 service html + 1 overview, found %d", len(list))
	}
	b, e := os.ReadFile(filepath.Join(dir, "02-service.html"))
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(string(b), "سرویس جستجو مدیریت پرونده تسهیلاتی") {
		t.Fatal("missing search page content")
	}
	b, e = os.ReadFile(filepath.Join(dir, "07-service.html"))
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(string(b), "چاپ سند") {
		t.Fatal("printing document incorrectly inherited previous title")
	}
}

func Test165NeverCrossPollinateFieldsWhenSwaggerMethodDiffers(t *testing.T) {
	src := []sourceService{
		{Path: "/facilityAccount/{id}", Method: "GET", Name: "مشاهده پرونده", Input: []sourceField{{Name: "lookupId", Label: "شناسه جست‌وجو"}}},
		{Path: "/facilityAccount/{id}", Method: "DELETE", Name: "ابطال پرونده", Input: []sourceField{{Name: "revokeReason", Label: "دلیل ابطال"}}},
	}
	base := map[string]any{"services": []any{
		map[string]any{"serviceId": "SRV-001", "sourceMethod": "GET", "sourceEndpoint": "/facilityAccount/{id}", "effectiveContract": map[string]any{"method": "DELETE", "endpoint": "/facilityAccount/{id}"}, "requestFields": []any{}, "responseFields": []any{}},
		map[string]any{"serviceId": "SRV-002", "sourceMethod": "DELETE", "sourceEndpoint": "/facilityAccount/{id}", "effectiveContract": map[string]any{"method": "DELETE", "endpoint": "/facilityAccount/{id}"}, "requestFields": []any{}, "responseFields": []any{}},
	}}
	attachSourceEvidence(base, src, 1)
	svcs := asSlice(base["services"])
	one := anyMap(svcs[0])
	two := anyMap(svcs[1])
	first := asSlice(one["requestFields"])
	second := asSlice(two["requestFields"])
	if len(first) != 1 || pstr(anyMap(first[0]), "technicalName") != "lookupId" {
		t.Fatalf("wrong source fields for GET operation: %+v", first)
	}
	if len(second) != 1 || pstr(anyMap(second[0]), "technicalName") != "revokeReason" {
		t.Fatalf("wrong source fields for DELETE operation: %+v", second)
	}
}

func Test165PreviousFacilitySourceVersionIsNotForcedToCurrentCount(t *testing.T) {
	path := "/mnt/data/CCMS-ManageFacilityAccounts.14050721.docx"
	if _, err := os.Stat(path); err != nil {
		t.Skip("older source revision unavailable")
	}
	src, _, err := inspectSourceDOCX(path)
	if err != nil {
		t.Fatal(err)
	}
	ops := sourceServicesToEndpoints(src)
	if len(ops) != 16 {
		t.Fatalf("older Word revision has 16 independent business operations, got %d", len(ops))
	}
	present := false
	for _, op := range ops {
		if normalizeEndpoint(op.Path) == "/facilityaccount" && op.Method == "GET" {
			present = true
		}
	}
	if !present {
		t.Fatal("core search service was dropped from prior Word revision")
	}
}

func Test165DuplicateSourceTableWithConflictingContractIsReviewable(t *testing.T) {
	src := []sourceService{
		{Path: "/facilityPaymentItem/byFacilityPaymentId", Method: "GET", Name: "جستجوی پرداخت‌ها", Input: []sourceField{{Name: "facilityPaymentId", Type: "integer"}}},
		{Path: "/facilityPaymentItem/byFacilityPaymentId", Method: "GET", Name: "اطلاعات پرداخت پرونده", Input: []sourceField{{Name: "facilityAccountId", Type: "integer"}}},
	}
	ops := sourceServicesToEndpoints(src)
	if len(ops) != 1 {
		t.Fatalf("a repeated method+endpoint must only generate one operation: %d", len(ops))
	}
	base := map[string]any{"services": []any{map[string]any{"serviceId": "SRV-001", "sourceMethod": "GET", "sourceEndpoint": "/facilityPaymentItem/byFacilityPaymentId", "effectiveContract": map[string]any{"method": "GET", "endpoint": "/facilityPaymentItem/byFacilityPaymentId"}, "requestFields": []any{}, "responseFields": []any{}}}, "conflicts": []any{}, "analysisWarnings": []any{}}
	attachSourceEvidence(base, src, 10)
	first := asSlice(anyMap(asSlice(base["services"])[0])["requestFields"])
	if len(first) != 1 || pstr(anyMap(first[0]), "technicalName") != "facilityPaymentId" {
		t.Fatalf("last repeated table overwrote first verified source evidence: %+v", first)
	}
	auditRepeatedSourceOperations(base, src)
	conf := asSlice(base["conflicts"])
	foundDuplicate := false
	for _, item := range conf {
		m := anyMap(item)
		if pstr(m, "category") == "SOURCE_DUPLICATE_OPERATION" && asBool(m["humanReviewRequired"]) {
			foundDuplicate = true
		}
	}
	if !foundDuplicate {
		t.Fatalf("conflicting duplicate must require human review: %+v", conf)
	}
}
