package profiles

import (
	"context"
	"errors"
	"testing"

	"github.com/rodrigueghenda/jobira/internal/platform/mediaupload"
)

type passportFinalizeFixture struct {
	verificationError error
	promotionError    error
	registrationError error
	cleanupError      error
	calls             []string
}

func (f *passportFinalizeFixture) VerifyPortfolioVersion(
	ctx context.Context,
	ownerType string,
	ownerID uint,
	key string,
	inspector mediaupload.PortfolioVideoInspector,
) (*mediaupload.VerifiedPortfolioObject, error) {
	f.calls = append(f.calls, "verify")

	if f.verificationError != nil {
		return nil, f.verificationError
	}

	return &mediaupload.VerifiedPortfolioObject{
		ObjectKey: key,
		VersionID: "fixture-version",
		Metadata: mediaupload.PortfolioMetadata{
			Format: "photo",
		},
	}, nil
}

func (f *passportFinalizeFixture) PromotePortfolioVersion(
	ctx context.Context,
	ownerType string,
	ownerID uint,
	verified *mediaupload.VerifiedPortfolioObject,
) (string, error) {
	f.calls = append(f.calls, "promote")

	if f.promotionError != nil {
		return "", f.promotionError
	}

	return "fixture-final-key", nil
}

func (f *passportFinalizeFixture) RegisterPromotedPortfolioMedia(
	ctx context.Context,
	ownerID, projectID uint,
	verified *mediaupload.VerifiedPortfolioObject,
	finalKey, aiUsage string,
) (uint, error) {
	f.calls = append(f.calls, "register")

	if f.registrationError != nil {
		return 0, f.registrationError
	}

	return 100, nil
}

func (f *passportFinalizeFixture) DeletePortfolioFinal(
	ctx context.Context,
	ownerType string,
	ownerID uint,
	key string,
) error {
	f.calls = append(f.calls, "delete-final")
	return f.cleanupError
}

func (f *passportFinalizeFixture) DeletePortfolioPendingVersion(
	ctx context.Context,
	ownerType string,
	ownerID uint,
	verified *mediaupload.VerifiedPortfolioObject,
) error {
	f.calls = append(f.calls, "delete-pending")
	return f.cleanupError
}

func TestPassportPortfolioFinalization(t *testing.T) {
	ctx := context.Background()

	run := func(
		fixture *passportFinalizeFixture,
	) (PassportPortfolioFinalizeResult, error) {
		service := NewPassportPortfolioFinalizer(
			fixture, fixture, fixture, nil,
		)

		return service.Finalize(
			ctx, 10, 20, "fixture-pending-key", "none",
		)
	}

	assertCalls := func(
		t *testing.T,
		fixture *passportFinalizeFixture,
		expected ...string,
	) {
		t.Helper()

		if len(fixture.calls) != len(expected) {
			t.Fatalf(
				"expected calls %v, got %v",
				expected, fixture.calls,
			)
		}

		for i := range expected {
			if fixture.calls[i] != expected[i] {
				t.Fatalf(
					"expected calls %v, got %v",
					expected, fixture.calls,
				)
			}
		}
	}

	t.Run("01_successful_finalization", func(t *testing.T) {
		fixture := &passportFinalizeFixture{}

		result, err := run(fixture)

		if err != nil ||
			result.MediaID != 100 ||
			result.Format != "photo" ||
			result.CleanupPending {
			t.Fatalf("unexpected result: %+v %v", result, err)
		}

		assertCalls(
			t, fixture,
			"verify", "promote", "register", "delete-pending",
		)
	})

	t.Run("02_verification_and_promotion_fail_closed", func(t *testing.T) {
		fixture := &passportFinalizeFixture{
			verificationError: errors.New("invalid object"),
		}

		if _, err := run(fixture); err == nil {
			t.Fatal("verification failure ignored")
		}

		assertCalls(t, fixture, "verify")

		fixture = &passportFinalizeFixture{
			promotionError: errors.New("copy failed"),
		}

		if _, err := run(fixture); err == nil {
			t.Fatal("promotion failure ignored")
		}

		assertCalls(t, fixture, "verify", "promote")
	})

	t.Run("03_known_registration_failures_cleanup", func(t *testing.T) {
		for _, failure := range []error{
			ErrPassportMediaLimit,
			ErrPassportMediaDuplicate,
			ErrPassportForbidden,
			ErrPassportNotFound,
			ErrPassportPortfolioInvalid,
			ErrPassportMediaOwnership,
			ErrPassportMediaMetadata,
		} {
			fixture := &passportFinalizeFixture{
				registrationError: failure,
			}

			_, err := run(fixture)

			if !errors.Is(err, failure) {
				t.Fatalf("expected %v, got %v", failure, err)
			}

			assertCalls(
				t, fixture,
				"verify", "promote", "register", "delete-final",
			)
		}
	})

	t.Run("04_ambiguous_database_failure_preserves_object", func(t *testing.T) {
		fixture := &passportFinalizeFixture{
			registrationError: errors.New(
				"database connection lost during commit",
			),
		}

		if _, err := run(fixture); err == nil {
			t.Fatal("database failure ignored")
		}

		assertCalls(
			t, fixture, "verify", "promote", "register",
		)
	})

	t.Run("05_cleanup_failure_handling", func(t *testing.T) {
		failure := errors.New("storage cleanup failed")

		fixture := &passportFinalizeFixture{
			cleanupError: failure,
		}

		result, err := run(fixture)

		if err != nil ||
			result.MediaID != 100 ||
			!result.CleanupPending {
			t.Fatalf("unexpected result: %+v %v", result, err)
		}

		fixture = &passportFinalizeFixture{
			registrationError: ErrPassportMediaLimit,
			cleanupError:      failure,
		}

		_, err = run(fixture)

		if !errors.Is(err, ErrPassportMediaLimit) ||
			!errors.Is(err, failure) {
			t.Fatalf("cleanup error lost: %v", err)
		}
	})
}
