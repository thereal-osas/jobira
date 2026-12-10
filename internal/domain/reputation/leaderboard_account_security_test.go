package reputation

import (
    "context"
    "errors"
    "testing"
)

func TestCleaningLeaderboardAccountSecurity(t *testing.T) {
    cases := []struct {
        accountType string
        allowed bool
    }{
        {"company", true},
        {"duo", true},
        {"small_team", true},
        {"recruiter", false},
        {"household", false},
        {"business_client", false},
        {"solo", false},
        {"", false},
    }

    for _, tc := range cases {
        t.Run("account_"+tc.accountType, func(t *testing.T) {
            if got := supportedCleaningLeaderboardType(
                tc.accountType,
            ); got != tc.allowed {
                t.Fatalf(
                    "expected allowed=%v, got %v",
                    tc.allowed, got,
                )
            }

            if !tc.allowed {
                service := NewCompanyLeaderboardService(nil)

                result, err := service.ListTeam(
                    context.Background(),
                    tc.accountType,
                    20,
                    0,
                )

                if result != nil ||
                    !errors.Is(
                        err,
                        errUnsupportedCleaningLeaderboardType,
                    ) {
                    t.Fatalf(
                        "unsupported account reached repository: %v",
                        err,
                    )
                }
            }
        })
    }
}