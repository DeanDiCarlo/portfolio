package api

import (
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

const testProgress = `{"scope":"Trial","version":2,"reviewed":true,"reason":"Added review",
	"milestones":[{"name":"Review the evidence","status":"blocked","weight":100}]}`

const testActivity = `[
	{"date":"2026-12-17","category":"Research","title":"Zeta note","detail":"First on the tied date","slug":"zeta"},
	{"date":"2026-12-17","category":"Architecture","title":"Alpha note","detail":"Second on the tied date","slug":"alpha"},
	{"date":"2026-12-16","category":"Research","title":"Earlier note","detail":"Older evidence","slug":"zeta"}]`

const testSnapshot = `{"projects":[
	{"slug":"zeta","title":"Zeta","stage":"Discovery","progress":` + testProgress + `,
		"blocker":"Review pending","nextMilestone":"Review evidence","completion":0,"frozen":false},
	{"slug":"alpha","title":"Alpha","stage":"Archived","completion":null,"frozen":true}
	],"activity":` + testActivity + `,"asOf":"2026-12-17"}`

func TestLoadSnapshotRejectsInvalidData(t *testing.T) {
	replace := func(old, new string) string { return strings.Replace(testSnapshot, old, new, 1) }
	for _, tc := range []struct{ name, input string }{
		{"malformed", "["},
		{"null snapshot", "null"},
		{"trailing JSON", testSnapshot + "{}"},
		{"trailing invalid data", testSnapshot + "invalid"},
		{"missing projects", `{"activity":[],"asOf":""}`},
		{"no projects", `{"projects":[],"activity":[],"asOf":""}`},
		{"missing activity", replace(`"activity":`+testActivity+`,`, "")},
		{"null activity", replace(testActivity, "null")},
		{"missing asOf", replace(`,"asOf":"2026-12-17"`, "")},
		{"unknown project field", replace(`"title":"Zeta"`, `"title":"Zeta","body":"not public"`)},
		{"unknown nested field", replace(`"scope":"Trial"`, `"scope":"Trial","links":[]`)},
		{"unknown activity field", replace(`"detail":"Older evidence"`, `"detail":"Older evidence","id":"private"`)},
		{"empty slug", replace(`"slug":"zeta"`, `"slug":""`)},
		{"invalid slug", replace(`"slug":"zeta"`, `"slug":"Zeta/other"`)},
		{"duplicate slug", replace(`"slug":"alpha"`, `"slug":"zeta"`)},
		{"invalid stage", replace(`"stage":"Discovery"`, `"stage":"Live"`)},
		{"missing title", replace(`"title":"Zeta",`, "")},
		{"blank scope", replace(`"scope":"Trial"`, `"scope":"   "`)},
		{"missing reviewed flag", replace(`"reviewed":true,`, "")},
		{"missing milestone name", replace(`"name":"Review the evidence",`, "")},
		{"blank optional blocker", replace(`"blocker":"Review pending"`, `"blocker":" "`)},
		{"missing required boolean", replace(`,"frozen":false`, "")},
		{"wrong frozen value", replace(`"frozen":true`, `"frozen":false`)},
		{"missing nullable score", replace(`"completion":null,`, "")},
		{"incorrect score", replace(`"completion":0`, `"completion":25`)},
		{"out of range score", replace(`"completion":0`, `"completion":101`)},
		{"score without a scope", replace(`"completion":null`, `"completion":0`)},
		{"missing activity owner", replace(`,"slug":"zeta"}`, `}`)},
		{"unknown activity owner", replace(`"slug":"zeta"}`, `"slug":"missing"}`)},
		{"missing activity detail", replace(`"detail":"Older evidence",`, "")},
		{"invalid activity category", replace(`"category":"Research"`, `"category":"Other"`)},
		{"invalid activity date", replace(`"date":"2026-12-17"`, `"date":"2026-02-29"`)},
		{"activity out of date order", replace(`"date":"2026-12-16"`, `"date":"2026-12-30"`)},
		{"activity tie out of project order", strings.NewReplacer(
			`"detail":"First on the tied date","slug":"zeta"`, `"detail":"First on the tied date","slug":"alpha"`,
			`"detail":"Second on the tied date","slug":"alpha"`, `"detail":"Second on the tied date","slug":"zeta"`,
		).Replace(testSnapshot)},
		{"wrong asOf", replace(`"asOf":"2026-12-17"`, `"asOf":""`)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := LoadSnapshot(strings.NewReader(tc.input)); err == nil {
				t.Fatal("accepted invalid snapshot")
			}
		})
	}
}

func TestLoadCommittedSnapshot(t *testing.T) {
	f, err := os.Open("../../../generated/observatory.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	s, err := LoadSnapshot(f)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	NewHandler(s).ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/projects/finsight/health", nil))
	if rec.Code != 200 {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	assertJSON(t, rec.Body.Bytes(), `{"slug":"finsight","status":"not_monitored"}`)
}
