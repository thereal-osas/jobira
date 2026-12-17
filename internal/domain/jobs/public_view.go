package jobs

import "github.com/rodrigueghenda/jobira/internal/domain/geolocation"

// publicJob hides the exact address. Anyone can open the public job pages, so
// they only show the area. The client sees the full address in their own jobs,
// and the booked professional in their work history.
func publicJob(job Job) Job {
	job.Location = geolocation.PublicArea(job.Location)
	job.Latitude = geolocation.PublicCoordinate(job.Latitude)
	job.Longitude = geolocation.PublicCoordinate(job.Longitude)

	return job
}

func publicJobs(list []Job) []Job {
	result := make([]Job, len(list))
	for i, job := range list {
		result[i] = publicJob(job)
	}

	return result
}
