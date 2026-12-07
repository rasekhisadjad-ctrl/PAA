package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestTitledDOCXEnumTables(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample.docx")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	member, err := z.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	table := docxTable([]string{"مقدار عددی", "نام فنی", "شرح"}, [][]string{{"0", "Unknown", "نامشخص"}, {"1", "Active", "فعال"}})
	body := `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` +
		docxP("RecordStatus", "", false, false) + table +
		docxP("NoticeType — از نوع Flags", "", false, false) + table +
		docxP("جدول نمونهٔ عمومی", "", false, false) + table +
		"</w:body></w:document>"
	if _, err = member.Write([]byte(body)); err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	result := mergeTitledDOCXEnums(nil, path)
	if len(result) != 2 {
		t.Fatalf("want two groups, got %v", result)
	}
	for _, entry := range result {
		values := asSlice(anyMap(entry)["values"])
		if len(values) != 2 || pstr(anyMap(values[0]), "code") != "0" || pstr(anyMap(values[1]), "value") != "Active" {
			t.Fatalf("explicit values missing: %v", entry)
		}
	}
}

func TestProvidedPlanDOCXEnumTables(t *testing.T) {
	path := os.Getenv("PAA_ENUM_VERIFY_DOCX")
	if path == "" {
		t.Skip("source document is verified separately without including it in the release")
	}
	a := map[string]any{}
	txt, err := extractAPIDocText(path)
	if err != nil {
		t.Fatal(err)
	}
	annotateOutputEvidence(a, txt, path)
	want := map[string]bool{"RecordStatus": false, "AttorneyDepositCancelType": false, "AttorneyDepositFilterType": false, "AttorneyDepositStatus": false, "AttorneyDepositNoticeType": false, "AttorneyDepositBrokerPermissionType": false, "DepositRelationType": false, "DepositState": false}
	for _, entry := range asSlice(a["enums"]) {
		m := anyMap(entry)
		name := pstr(m, "name")
		if _, ok := want[name]; ok && len(asSlice(m["values"])) >= 2 {
			want[name] = true
			t.Log(name, len(asSlice(m["values"])))
		}
	}
	for name, ok := range want {
		if !ok {
			t.Errorf("missing evidenced enum: %s", name)
		}
	}
}
