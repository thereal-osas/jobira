
BEGIN;

-- Create a temporary London job.
INSERT INTO jobs (
    client_id,
    title,
    description,
    location,
    job_type,
    budget,
    status,
    listing_type,
    latitude,
    longitude
)
VALUES (
    5,
    'Radius Integration Test',
    'Temporary test job for radius matching',
    'Canary Wharf, London',
    'domestic',
    100,
    'open',
    'shift',
    51.5061,
    -0.0181
);

-- Apply using cleaner 7.
INSERT INTO applications (
    job_id,
    cleaner_id,
    cover_message,
    proposed_rate,
    status
)
SELECT
    id,
    7,
    'Radius integration test application',
    100,
    'pending'
FROM jobs
WHERE title = 'Radius Integration Test'
  AND client_id = 5;

-- Verify the applicant-to-profile JOIN.
SELECT
    a.id AS application_id,
    a.cleaner_id,
    cp.user_id AS profile_user_id,
    cp.travel_radius_miles,
    j.latitude AS job_latitude,
    j.longitude AS job_longitude,
    cp.latitude AS cleaner_latitude,
    cp.longitude AS cleaner_longitude,
    CASE
        WHEN cp.user_id = a.cleaner_id
        THEN 'PASS'
        ELSE 'FAIL'
    END AS profile_join_check
FROM applications a
INNER JOIN jobs j
    ON j.id = a.job_id
INNER JOIN users u
    ON u.id = a.cleaner_id
LEFT JOIN cleaner_profiles cp
    ON cp.user_id = a.cleaner_id
WHERE j.title = 'Radius Integration Test'
  AND j.client_id = 5;

-- Confirm there are no duplicate applicants.
SELECT
    a.cleaner_id,
    COUNT(*) AS applicant_rows,
    CASE
        WHEN COUNT(*) = 1 THEN 'PASS'
        ELSE 'FAIL'
    END AS duplicate_check
FROM applications a
INNER JOIN jobs j
    ON j.id = a.job_id
LEFT JOIN cleaner_profiles cp
    ON cp.user_id = a.cleaner_id
WHERE j.title = 'Radius Integration Test'
  AND j.client_id = 5
GROUP BY a.cleaner_id;


-- Execute the complete ListCandidates SELECT.
SELECT
    a.id,
    a.job_id,
    j.client_id,
    a.cleaner_id,

    COALESCE(u.full_name, ''),

    COALESCE(j.job_type, ''),
    COALESCE(j.location, ''),

    COALESCE(cp.location, ''),
    COALESCE(cp.postcode_area, ''),
    COALESCE(cp.services_offered, ''),
    COALESCE(cp.availability_status, ''),

    COALESCE(cp.is_verified, false),

    COALESCE(cp.reliability_score, 0),
    COALESCE(cp.response_rate, 0),
    COALESCE(cr.average_response_minutes, 0),

    COALESCE(cr.average_rating, 0),
    COALESCE(cr.total_reviews, 0),
    COALESCE(cr.badge, ''),

    j.latitude,
    j.longitude,
    cp.latitude,
    cp.longitude,
    COALESCE(cp.travel_radius_miles, 0)

FROM applications a
INNER JOIN jobs j
    ON j.id = a.job_id
INNER JOIN users u
    ON u.id = a.cleaner_id
LEFT JOIN cleaner_profiles cp
    ON cp.user_id = a.cleaner_id
LEFT JOIN cleaner_reputation cr
    ON cr.cleaner_id = a.cleaner_id

WHERE a.job_id IN (
    SELECT id
    FROM jobs
    WHERE title = 'Radius Integration Test'
      AND client_id = 5
)
AND j.client_id = 5
AND a.status IN ('pending', 'shortlisted')

ORDER BY a.created_at ASC;

ROLLBACK;
