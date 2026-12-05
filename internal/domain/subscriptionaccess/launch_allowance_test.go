package subscriptionaccess

import "testing"

func TestCommercialLaunchAllowance(t *testing.T) {
	t.Run("launch_cleaner_exhausted_free_allowance", func(t *testing.T) {
		status := &CleanerAccessStatus{
			LaunchGraceActive:    true,
			FreeApplicationsUsed: 5,
			FreeApplicationLimit: 5,
			ApplicationCount:     100,
			ApplicationsToday:    20,
		}

		if !cleanerApplicationAllowed(status) {
			t.Fatal("launch application incorrectly rejected")
		}
	})

	t.Run("expired_launch_cleaner_exhausted", func(t *testing.T) {
		status := &CleanerAccessStatus{
			FreeApplicationsUsed: 5,
			FreeApplicationLimit: 5,
		}

		if cleanerApplicationAllowed(status) {
			t.Fatal("expired launch bypassed free allowance")
		}
	})

	t.Run("expired_launch_unused_allowance_preserved", func(t *testing.T) {
		status := &CleanerAccessStatus{
			FreeApplicationsUsed: 2,
			FreeApplicationLimit: 5,
			ApplicationCount:     100,
		}

		if !cleanerApplicationAllowed(status) {
			t.Fatal("unused free allowance was lost")
		}

		if RemainingLifetimeAllowance(
			status.FreeApplicationsUsed,
			status.FreeApplicationLimit,
		) != 3 {
			t.Fatal("incorrect remaining free allowance")
		}
	})

	t.Run("launch_cleaner_negative_usage_rejected", func(t *testing.T) {
		status := &CleanerAccessStatus{
			LaunchGraceActive:    true,
			FreeApplicationsUsed: -1,
		}

		if cleanerApplicationAllowed(status) {
			t.Fatal("invalid usage accepted")
		}
	})

	t.Run("launch_client_exhausted_free_posts", func(t *testing.T) {
		status := &ClientAccessStatus{
			LaunchGraceActive: true,
			FreeJobPostsUsed:  2,
			FreeJobPostLimit:  2,
			JobPostCount:      100,
		}

		if !launchPostingAllowed(status) {
			t.Fatal("launch posting incorrectly rejected")
		}
	})

	t.Run("launch_client_daily_limit_bypassed", func(t *testing.T) {
		status := &ClientAccessStatus{
			LaunchGraceActive: true,
			JobsPostedToday:   20,
			DailyJobPostLimit: 5,
		}

		if !launchPostingAllowed(status) {
			t.Fatal("legacy daily limit restricted launch posting")
		}
	})

	t.Run("expired_launch_client_rejected", func(t *testing.T) {
		status := &ClientAccessStatus{
			LaunchGraceActive: false,
			FreeJobPostsUsed:  2,
			FreeJobPostLimit:  2,
		}

		if launchPostingAllowed(status) {
			t.Fatal("expired launch granted promotional posting")
		}
	})

	t.Run("launch_client_negative_usage_rejected", func(t *testing.T) {
		status := &ClientAccessStatus{
			LaunchGraceActive: true,
			JobsPostedToday:   -1,
		}

		if launchPostingAllowed(status) {
			t.Fatal("invalid posting usage accepted")
		}
	})

	t.Run("launch_does_not_consume_permanent_allowances", func(t *testing.T) {
		if ConsumesLifetimeAllowance(
			false, false, true, false,
		) {
			t.Fatal("launch activity consumed free allowance")
		}

		if ConsumesLifetimeAllowance(
			false, true, false, false,
		) {
			t.Fatal("trial activity consumed free allowance")
		}

		if ConsumesLifetimeAllowance(
			true, false, false, false,
		) {
			t.Fatal("paid activity consumed free allowance")
		}
	})

	t.Run("normal_free_allowance_resumes_after_launch", func(t *testing.T) {
		if !ConsumesLifetimeAllowance(
			false, false, false, false,
		) {
			t.Fatal("normal free activity bypassed allowance")
		}

		if RemainingLifetimeAllowance(1, 2) != 1 {
			t.Fatal("remaining free post lost")
		}

		if RemainingLifetimeAllowance(3, 5) != 2 {
			t.Fatal("remaining free applications lost")
		}

		if launchApplicationAllowed(nil) ||
			launchPostingAllowed(nil) {
			t.Fatal("missing access record granted promotion")
		}
	})
}
