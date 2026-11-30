package bookings

import (
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestRecurringPropertyLifecycleSQL(t *testing.T) {
	filename := "recurring_cancellation_repository_sql.go"

	parsed, err := parser.ParseFile(
		token.NewFileSet(),
		filename,
		nil,
		0,
	)

	if err != nil {
		t.Fatal(err)
	}

	var statements []string

	ast.Inspect(parsed, func(node ast.Node) bool {
		literal, ok := node.(*ast.BasicLit)

		if !ok || literal.Kind != token.STRING {
			return true
		}

		value, err := strconv.Unquote(literal.Value)

		if err != nil {
			t.Fatal(err)
		}

		normalized := strings.ToLower(
			strings.Join(strings.Fields(value), " "),
		)

		statements = append(statements, normalized)

		return true
	})

	updatePattern := regexp.MustCompile(
		`\bupdate\s+(?:public\.)?(bookings|booking_recurring_series)\b`,
	)

	deletePattern := regexp.MustCompile(
		`\bdelete\s+from\s+(?:public\.)?(bookings|booking_recurring_series)\b`,
	)

	setPattern := regexp.MustCompile(
		`\bset\s+(.+?)(?:\s+where\b|\s+returning\b|$)`,
	)

	protectedColumns := []string{
		"id",
		"property_id",
		"job_id",
		"application_id",
		"client_id",
		"cleaner_id",
		"hiring_company_id",
		"provider_company_id",
		"recurring_series_id",
	}

	tables := []string{
		"bookings",
		"booking_recurring_series",
	}

	for _, table := range tables {
		table := table

		t.Run(table, func(t *testing.T) {
			var assignments []string

			for _, statement := range statements {
				match := updatePattern.FindStringSubmatch(
					statement,
				)

				if len(match) != 2 || match[1] != table {
					continue
				}

				setClause := setPattern.FindStringSubmatch(
					statement,
				)

				if len(setClause) != 2 {
					t.Fatalf(
						"unable to inspect UPDATE assignments: %s",
						statement,
					)
				}

				assignments = append(
					assignments,
					setClause[1],
				)
			}

			if len(assignments) == 0 {
				t.Fatalf(
					"no lifecycle UPDATE found for %s",
					table,
				)
			}

			for _, column := range protectedColumns {
				column := column

				t.Run("preserve_"+column, func(t *testing.T) {
					assignmentPattern := regexp.MustCompile(
						`\b` +
							regexp.QuoteMeta(column) +
							`\b\s*=`,
					)

					for _, assignment := range assignments {
						if assignmentPattern.MatchString(
							assignment,
						) {
							t.Fatalf(
								"%s lifecycle modifies %s: %s",
								table,
								column,
								assignment,
							)
						}
					}
				})
			}

			t.Run("preserve_rows", func(t *testing.T) {
				for _, statement := range statements {
					match := deletePattern.FindStringSubmatch(
						statement,
					)

					if len(match) == 2 && match[1] == table {
						t.Fatalf(
							"cancellation deletes historical rows: %s",
							statement,
						)
					}
				}
			})

			t.Logf(
				"%s: inspected %d lifecycle UPDATE statements",
				table,
				len(assignments),
			)
		})
	}
}
