package matchscore

import (
	"context"
	"testing"
)

func candidateRadiusFloat(value float64) *float64 {
	return &value
}

func candidateRadiusData(
	id uint,
	jobLat, jobLon *float64,
	cleanerLat, cleanerLon *float64,
	radius int,
) CandidateData {
	return CandidateData{
		ApplicationID: id,
		JobID:         10,
		ClientID:      5,
		CleanerID:     id + 20,
		CleanerName:   "Test Cleaner",

		JobType:             "domestic",
		JobLocation:         "E14",
		CleanerLocation:     "E14",
		CleanerPostcodeArea: "E14",
		ServicesOffered:     "domestic cleaning",
		AvailabilityStatus:  "available",

		JobLatitude:       jobLat,
		JobLongitude:      jobLon,
		CleanerLatitude:   cleanerLat,
		CleanerLongitude:  cleanerLon,
		TravelRadiusMiles: radius,
	}
}

func rankRadiusCandidates(
	t *testing.T,
	candidates []CandidateData,
) *JobMatches {
	t.Helper()

	repo := &mockRepository{
		jobBelongsToClientFn: func(
			ctx context.Context,
			jobID, clientID uint,
		) (bool, error) {
			return true, nil
		},
		listCandidatesFn: func(
			ctx context.Context,
			jobID, clientID uint,
		) ([]CandidateData, error) {
			return candidates, nil
		},
	}

	result, err := NewService(repo).RankJobCandidates(
		context.Background(),
		10,
		5,
	)
	if err != nil {
		t.Fatalf("RankJobCandidates failed: %v", err)
	}

	return result
}

func TestRankJobCandidates_ApplicantRadius(t *testing.T) {
	candidates := []CandidateData{
		candidateRadiusData(
			1,
			candidateRadiusFloat(51.5061),
			candidateRadiusFloat(-0.0181),
			candidateRadiusFloat(51.4826),
			candidateRadiusFloat(0.0077),
			15,
		),
		candidateRadiusData(
			2,
			candidateRadiusFloat(51.5061),
			candidateRadiusFloat(-0.0181),
			candidateRadiusFloat(53.4808),
			candidateRadiusFloat(-2.2426),
			15,
		),
	}

	result := rankRadiusCandidates(t, candidates)

	if result.TotalApplicants != 2 {
		t.Fatalf(
			"expected both applicants, got %d",
			result.TotalApplicants,
		)
	}

	found := make(map[uint]CleanerMatch)
	for _, match := range result.Matches {
		found[match.ApplicationID] = match
	}

	nearby, ok := found[1]
	if !ok {
		t.Fatal("nearby applicant missing")
	}

	if nearby.WithinTravelRadius == nil ||
		!*nearby.WithinTravelRadius {
		t.Fatal("expected nearby applicant within radius")
	}

	if nearby.DistanceMiles == nil ||
		*nearby.DistanceMiles > 15 {
		t.Fatal("expected nearby applicant within 15 miles")
	}

	distant, ok := found[2]
	if !ok {
		t.Fatal("distant applicant missing")
	}

	t.Logf(
		"Distant applicant: distance=%v, within_radius=%v",
		distant.DistanceMiles,
		distant.WithinTravelRadius,
	)

	if distant.DistanceMiles != nil {
		t.Logf("Calculated distance: %.2f miles", *distant.DistanceMiles)
	}

	if distant.WithinTravelRadius != nil {
		t.Logf("Within radius: %t", *distant.WithinTravelRadius)
	}

	if distant.WithinTravelRadius == nil ||
		*distant.WithinTravelRadius {
		t.Fatal("expected distant applicant outside radius")
	}

	if distant.DistanceMiles == nil ||
		*distant.DistanceMiles <= 15 {
		t.Fatal("expected distant applicant beyond 15 miles")
	}
}

func TestRankJobCandidates_MissingCoordinates(t *testing.T) {
	candidate := candidateRadiusData(
		3,
		nil,
		nil,
		candidateRadiusFloat(51.5061),
		candidateRadiusFloat(-0.0181),
		15,
	)

	result := rankRadiusCandidates(
		t,
		[]CandidateData{candidate},
	)

	if result.TotalApplicants != 1 {
		t.Fatal("expected applicant to remain visible")
	}

	match := result.Matches[0]

	if match.DistanceMiles != nil {
		t.Fatal("expected unknown distance")
	}

	if match.WithinTravelRadius != nil {
		t.Fatal("expected unknown radius status")
	}
}

func TestRankJobCandidates_NoConfiguredRadius(t *testing.T) {
	candidate := candidateRadiusData(
		4,
		candidateRadiusFloat(51.5061),
		candidateRadiusFloat(-0.0181),
		candidateRadiusFloat(51.4826),
		candidateRadiusFloat(0.0077),
		0,
	)

	result := rankRadiusCandidates(
		t,
		[]CandidateData{candidate},
	)

	if result.TotalApplicants != 1 {
		t.Fatal("expected applicant to remain visible")
	}

	if result.Matches[0].WithinTravelRadius != nil {
		t.Fatal("expected unknown radius status")
	}
}

func TestRankJobCandidates_RadiusDoesNotChangeScore(t *testing.T) {
	nearby := candidateRadiusData(
		5,
		candidateRadiusFloat(51.5061),
		candidateRadiusFloat(-0.0181),
		candidateRadiusFloat(51.4826),
		candidateRadiusFloat(0.0077),
		15,
	)

	distant := nearby
	distant.ApplicationID = 6
	distant.CleanerID = 26
	distant.CleanerLatitude = candidateRadiusFloat(53.4808)
	distant.CleanerLongitude = candidateRadiusFloat(-2.2426)

	result := rankRadiusCandidates(
		t,
		[]CandidateData{nearby, distant},
	)

	if result.TotalApplicants != 2 {
		t.Fatal("expected both applicants")
	}

	if result.Matches[0].MatchScore !=
		result.Matches[1].MatchScore {
		t.Fatal("radius unexpectedly changed match score")
	}
}
