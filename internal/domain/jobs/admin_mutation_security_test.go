package jobs

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestAdministratorMutationPublishingSecurity(t *testing.T) {
	cases := []struct {
		name             string
		actorRole        string
		actorStatus      string
		ownerRole        string
		ownerFamily      string
		ownerStatus      string
		company          bool
		missingWorkspace bool
		property         bool
		missingProperty  bool
		changedPurpose   bool
		wantForbidden    bool
	}{
		{
			name: "eligible_household_owner",
		},
		{
			name:        "eligible_business_owner",
			ownerFamily: "business_client",
		},
		{
			name:          "suspended_publishing_owner",
			ownerStatus:   "suspended",
			wantForbidden: true,
		},
		{
			name:          "ineligible_publishing_owner",
			ownerRole:     "cleaner",
			ownerFamily:   "solo",
			wantForbidden: true,
		},
		{
			name:          "suspended_administrator",
			actorStatus:   "suspended",
			wantForbidden: true,
		},
		{
			name:          "nonadministrator_outsider",
			actorRole:     "client",
			wantForbidden: true,
		},
		{
			name:     "valid_owner_property",
			property: true,
		},
		{
			name:            "unrelated_or_missing_property",
			property:        true,
			missingProperty: true,
			wantForbidden:   true,
		},
		{
			name:             "missing_workspace_owner",
			company:          true,
			missingWorkspace: true,
			wantForbidden:    true,
		},
		{
			name:           "immutable_purpose_change",
			changedPurpose: true,
			wantForbidden:  true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			repo := &SQLRepository{db: db}

			const adminID uint = 91

			persisted := legacyMutationJob(12)
			candidate := *persisted

			if tc.company {
				companyID := uint(3)
				persisted.CompanyID = &companyID
				candidate.CompanyID = &companyID
			}

			if tc.property {
				propertyID := uint(20)
				candidate.PropertyID = &propertyID
				candidate.propertyIDChanged = true
			}

			if tc.changedPurpose {
				candidate.JobPurpose = "commercial_cleaning"
			}

			actorRole := tc.actorRole
			if actorRole == "" {
				actorRole = "admin"
			}

			actorStatus := tc.actorStatus
			if actorStatus == "" {
				actorStatus = "active"
			}

			ownerRole := tc.ownerRole
			if ownerRole == "" {
				ownerRole = "client"
			}

			ownerFamily := tc.ownerFamily
			if ownerFamily == "" {
				ownerFamily = "household"
			}

			ownerStatus := tc.ownerStatus
			if ownerStatus == "" {
				ownerStatus = "active"
			}

			mock.ExpectBegin()

			expectLegacyMutationLock(mock, persisted.ID).
				WillReturnRows(
					sqlmock.NewRows([]string{
						"id", "client_id", "company_id",
						"property_id", "job_purpose",
						"job_type", "listing_type",
						"status", "updated_at",
					}).AddRow(
						persisted.ID,
						persisted.ClientID,
						persisted.CompanyID,
						persisted.PropertyID,
						persisted.JobPurpose,
						persisted.JobType,
						persisted.ListingType,
						persisted.Status,
						persisted.UpdatedAt,
					),
				)

			mock.ExpectQuery(
				`SELECT role, account_status\s+FROM users\s+WHERE id = \$1\s+FOR SHARE`,
			).WithArgs(adminID).WillReturnRows(
				sqlmock.NewRows([]string{
					"role", "account_status",
				}).AddRow(actorRole, actorStatus),
			)

			earlyRejection :=
				actorRole != "admin" ||
					actorStatus != "active" ||
					tc.changedPurpose

			if !earlyRejection {
				if tc.missingWorkspace {
					mock.ExpectQuery(
						`SELECT owner_id\s+FROM companies\s+WHERE id = \$1\s+FOR SHARE`,
					).WithArgs(*persisted.CompanyID).
						WillReturnRows(
							sqlmock.NewRows([]string{"owner_id"}),
						)
				} else {
					mock.ExpectQuery(
						`SELECT role,\s+COALESCE\(account_family, ''\),\s+account_status\s+FROM users\s+WHERE id = \$1\s+FOR SHARE`,
					).WithArgs(persisted.ClientID).
						WillReturnRows(
							sqlmock.NewRows([]string{
								"role",
								"account_family",
								"account_status",
							}).AddRow(
								ownerRole,
								ownerFamily,
								ownerStatus,
							),
						)

					if tc.property {
						rows := sqlmock.NewRows([]string{
							"property_type",
							"property_purpose",
						})

						if !tc.missingProperty {
							rows.AddRow(
								"house",
								"personal_cleaning",
							)
						}

						mock.ExpectQuery(
							`SELECT property_type,\s+COALESCE\(property_purpose, ''\)[\s\S]*FROM property_profiles[\s\S]*FOR SHARE`,
						).WithArgs(
							*candidate.PropertyID,
							nil,
							persisted.ClientID,
						).WillReturnRows(rows)
					}
				}
			}

			if tc.wantForbidden {
				mock.ExpectRollback()
			} else {
				mock.ExpectExec(
					`(?s)UPDATE jobs.*property_id.*AND status = \$14.*AND updated_at = \$15`,
				).WithArgs(
					candidate.Title,
					candidate.Description,
					candidate.Location,
					candidate.Latitude,
					candidate.Longitude,
					candidate.JobType,
					candidate.ListingType,
					candidate.Budget,
					candidate.Status,
					sqlmock.AnyArg(),
					candidate.ID,
					candidate.propertyIDChanged,
					candidate.PropertyID,
					persisted.Status,
					persisted.UpdatedAt,
					candidate.JobPurpose,
					candidate.RequiresRightToWork,
				).WillReturnResult(
					sqlmock.NewResult(0, 1),
				)

				mock.ExpectCommit()
			}

			err = repo.UpdateProtectedAs(
				context.Background(),
				adminID,
				&candidate,
				persisted.Status,
				persisted.UpdatedAt,
				true,
			)

			if tc.wantForbidden {
				if !errors.Is(err, ErrForbidden) {
					t.Fatalf(
						"expected forbidden, got %v", err,
					)
				}

				if !candidate.UpdatedAt.Equal(
					persisted.UpdatedAt,
				) {
					t.Fatal(
						"rejected mutation changed version",
					)
				}
			} else {
				if err != nil {
					t.Fatalf(
						"expected successful mutation: %v", err,
					)
				}

				if candidate.ClientID != persisted.ClientID {
					t.Fatal("job ownership changed")
				}

				if !candidate.UpdatedAt.After(
					persisted.UpdatedAt,
				) {
					t.Fatal("job version did not advance")
				}
			}

			assertLegacyMutationExpectations(t, mock)
		})
	}
}
