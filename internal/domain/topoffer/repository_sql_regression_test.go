package topoffer

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestTopOfferSQLRegression(t *testing.T) {
	source, err := os.ReadFile("repository_sql.go")
	if err != nil {
		t.Fatal(err)
	}

	content := string(source)

	methods := []string{
		"GetJobContext",
		"ListOfferCandidates",
		"GetApplicationCandidate",
		"CountOffers",
	}

	queries := make(map[string]string)

	for _, method := range methods {
		pattern := `(?s)func \(r \*SQLRepository\) ` +
			method + `\(.*?query := ` + "`" + `(.*?)` + "`"

		match := regexp.MustCompile(pattern).FindStringSubmatch(content)
		if len(match) != 2 {
			t.Fatalf("SQL query not found for %s", method)
		}

		queries[method] = match[1]
	}

	if regexp.MustCompile(`(?i)location\s*,\s*FROM jobs`).
		MatchString(queries["GetJobContext"]) {
		t.Fatal("GetJobContext contains trailing SELECT comma")
	}

	if !regexp.MustCompile(`(?is)'pending'\s*,\s*'shortlisted'`).
		MatchString(queries["CountOffers"]) {
		t.Fatal("CountOffers must include pending and shortlisted statuses")
	}

	for _, method := range []string{
		"ListOfferCandidates",
		"GetApplicationCandidate",
	} {
		query := queries[method]

		required := []string{
			"JOIN users u",
			"LEFT JOIN cleaner_profiles cp",
			"LEFT JOIN cleaner_reputation cr",
			"vr.verification_type = 'dbs_check'",
			"vr.status = 'approved'",
			"vr.expires_at IS NULL OR vr.expires_at > NOW()",
		}

		for _, fragment := range required {
			if !strings.Contains(query, fragment) {
				t.Errorf("%s missing SQL fragment: %s", method, fragment)
			}
		}

		if strings.Count(query, "LEFT JOIN cleaner_profiles cp") != 1 {
			t.Errorf("%s must join cleaner_profiles exactly once", method)
		}
	}
}
