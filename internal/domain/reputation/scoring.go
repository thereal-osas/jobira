package reputation

import "math"

func calculateReputationScore(r *CleanerReputation) int {
	if r == nil {
		return 0
	}

	// Reviews: maximum 30 points.
	// Full review confidence after 3 reviews.
	reviews := math.Max(0, float64(r.TotalReviews))
	rating := math.Max(0, math.Min(5, r.AverageRating))
	reviewConfidence := math.Min(reviews/3, 1)
	reviewPoints := (rating / 5) * reviewConfidence * 30

	// Completed jobs: maximum 25 points
	// Full poinnts after 5 completed jobs.
	jobs := math.Max(0, float64(r.CompletedJobs))
	jobPoints := math.Min(jobs/5, 1) * 25

	// Reliability: maximum 20 points.
	reliability := math.Max(
		0,
		math.Min(100, float64(r.ReliabilityScore)),
	)
	reliabilityPoints := reliability * 0.20

	// Repeat clients: maximum 15 points.
	// Full repeat points after 2 repeat clients.
	repeats := math.Max(0, float64(r.RepeatClients))
	repeatPoints := math.Min(repeats/2, 1) * 15

	// Approved identity verification: maximum 10 points.
	verificationPoints := 0.0
	if r.IsVerified {
		verificationPoints = 10
	}

	total := reviewPoints +
		jobPoints +
		reliabilityPoints +
		repeatPoints +
		verificationPoints

	return int(math.Max(0, math.Min(100, math.Round(total))))

}
