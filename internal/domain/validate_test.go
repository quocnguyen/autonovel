package domain

import (
	"strings"
	"testing"
)

func cleanReviewJSON(status string, issues string, requiredBeatsStatus string, missing string) string {
	pass := `{"status":"pass","evidence":"ok"}`
	return `{"chapterNumber":1,"status":"` + status + `","acceptance":{` +
		`"requiredBeats":{"status":"` + requiredBeatsStatus + `","evidence":"beats","missingBeats":[` + missing + `]},` +
		`"narrativeProgress":` + pass + `,"characterProgress":` + pass + `,"foreshadowProgress":` + pass + `,` +
		`"storyBibleConsistency":` + pass + `,"proseRhythm":` + pass + `,"endingHook":` + pass + `,"repetition":` + pass + `},` +
		`"issues":[` + issues + `]}`
}

const oneIssue = `{"severity":"medium","category":"pacing","description":"d","evidence":"e","suggestion":"s"}`

func TestCleanReviewAdvances(t *testing.T) {
	r, err := ParseChapterReview(cleanReviewJSON("clean", "", "pass", ""))
	if err != nil {
		t.Fatalf("clean review rejected: %v", err)
	}
	if r.Status != ReviewClean {
		t.Fatalf("status = %q, want clean", r.Status)
	}
}

func TestChapterReviewGateRules(t *testing.T) {
	cases := []struct {
		name    string
		json    string
		wantErr string
	}{
		{
			name:    "clean with an issue is contradictory",
			json:    cleanReviewJSON("clean", oneIssue, "pass", ""),
			wantErr: "status clean requires all acceptance checks to pass",
		},
		{
			name:    "issues_found without issues",
			json:    cleanReviewJSON("issues_found", "", "pass", ""),
			wantErr: "issues_found requires at least one issue",
		},
		{
			name:    "missing beats must mark requiredBeats fail",
			json:    cleanReviewJSON("issues_found", oneIssue, "pass", `"hook"`),
			wantErr: "requiredBeats must be fail when missingBeats is not empty",
		},
		{
			// Same ordering as the TypeScript handler: the "issues_found needs an
			// issue" rule fires before the failed-acceptance rule, which is
			// therefore unreachable for valid statuses.
			name:    "failed acceptance with issues_found and no issues",
			json:    strings.Replace(cleanReviewJSON("issues_found", "", "fail", ""), `"status":"pass","evidence":"beats"`, `"status":"fail","evidence":"beats"`, 1),
			wantErr: "issues_found requires at least one issue",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseChapterReview(tc.json)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err = %v, want containing %q", err, tc.wantErr)
			}
		})
	}
}

func TestNovelMetadataDefaultsAndValidation(t *testing.T) {
	m, err := ParseNovelMetadata(`{"title":"T","genre":"g","premise":"p","coreCast":[{"name":"A","role":"r","description":"d"}]}`)
	if err != nil {
		t.Fatalf("valid metadata rejected: %v", err)
	}
	if m.Language != "en-US" || m.Style == "" {
		t.Fatalf("defaults not applied: language=%q style=%q", m.Language, m.Style)
	}

	_, err = ParseNovelMetadata(`{"title":"","genre":"g","premise":"p","coreCast":[]}`)
	if err == nil {
		t.Fatal("expected validation error")
	}
	for _, want := range []string{"title", "coreCast"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err, want)
		}
	}
}

func TestStyleGuideRequiresAntiPatterns(t *testing.T) {
	_, err := ParseStyleGuide(`{"narrativeVoice":"v","pacing":"p","diction":"d","dialogueRules":["x"],"prohibitedPatterns":["y"],` +
		`"proseRhythm":{"sentenceRhythm":"s","paragraphing":"p","interiorityMode":"i","emphasisBudget":"e","antiPatterns":[]},` +
		`"sampleParagraph":"s","consistencyChecks":["c"]}`)
	if err == nil || !strings.Contains(err.Error(), "proseRhythm.antiPatterns") {
		t.Fatalf("err = %v, want antiPatterns error", err)
	}
}

func TestMalformedJSONIsReported(t *testing.T) {
	if _, err := ParseMemoryCard(`{"summary":`); err == nil || !strings.Contains(err.Error(), "invalid JSON") {
		t.Fatalf("err = %v, want invalid JSON", err)
	}
}
