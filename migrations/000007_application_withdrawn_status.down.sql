DELETE FROM application_timeline
WHERE status = 'withdrawn';

ALTER TABLE application_timeline
DROP CONSTRAINT IF EXISTS application_timeline_valid_status;

ALTER TABLE application_timeline
ADD CONSTRAINT application_timeline_valid_status
CHECK (
    status IN (
        'pending',
        'shortlisted',
        'invited',
        'accepted',
        'rejected',
        'completed',
        'cancelled'
    )
);