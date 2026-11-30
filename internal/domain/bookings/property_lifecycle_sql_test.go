package bookings

import (
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strconv"
	"testing"
)

func TestBookingPropertyLifecycleSQLPreservation(t *testing.T) {
	methods := []string{
		"UpdateStatus",
		"ConfirmWithProvider",
		"Complete",
		"Cancel",
		"Close",
		"CloseWithTransaction",
		"ReportNoShow",
		"RespondToNoShow",
		"ReviewNoShow",
		"Mark24HourReminderSent",
		"Mark2HourReminderSent",
	}

	source, err := parser.ParseFile(
		token.NewFileSet(),
		"repository_sql.go",
		nil,
		0,
	)

	if err != nil {
		t.Fatalf("parse booking repository: %v", err)
	}

	updatePattern := regexp.MustCompile(
		`(?i)\bUPDATE\s+bookings\s+SET\b`,
	)

	propertyPattern := regexp.MustCompile(
		`(?i)\bproperty_id\b`,
	)

	for _, method := range methods {
		t.Run(method, func(t *testing.T) {
			foundMethod := false
			updateCount := 0

			for _, declaration := range source.Decls {
				fn, ok := declaration.(*ast.FuncDecl)

				if !ok ||
					fn.Recv == nil ||
					fn.Name.Name != method {
					continue
				}

				foundMethod = true

				ast.Inspect(fn.Body, func(node ast.Node) bool {
					literal, ok := node.(*ast.BasicLit)

					if !ok || literal.Kind != token.STRING {
						return true
					}

					query, err := strconv.Unquote(literal.Value)

					if err != nil {
						t.Fatalf("decode SQL literal: %v", err)
					}

					if !updatePattern.MatchString(query) {
						return true
					}

					updateCount++

					if propertyPattern.MatchString(query) {
						t.Errorf(
							"%s booking UPDATE references property_id",
							method,
						)
					}

					return true
				})
			}

			if !foundMethod {
				t.Fatalf("repository method %s not found", method)
			}

			if updateCount == 0 {
				t.Fatalf(
					"no booking UPDATE inspected for %s",
					method,
				)
			}
		})
	}
}
