-- Super admins can let a restricted admin open and review verification
-- documents (ID, DBS, right to work, insurance).
BEGIN;

ALTER TABLE restricted_administrator_permissions
    DROP CONSTRAINT restricted_admin_known_permission;

ALTER TABLE restricted_administrator_permissions
    ADD CONSTRAINT restricted_admin_known_permission
    CHECK (permission IN (
        'users.read',
        'users.moderate',
        'jobs.read',
        'jobs.moderate',
        'applications.read',
        'applications.moderate',
        'bookings.read',
        'reports.read',
        'reports.moderate',
        'media.moderate',
        'subscriptions.status.read',
        'analytics.operations.read',
        'verifications.review'
    ));

-- An approved ID check is what makes a professional verified. Bring profiles
-- approved before this rule into line.
UPDATE cleaner_profiles cp
SET is_verified = TRUE,
    verification_status = 'verified',
    updated_at = NOW()
WHERE NOT cp.is_verified
  AND EXISTS (
      SELECT 1
      FROM verification_requests vr
      WHERE vr.user_id = cp.user_id
        AND vr.company_id IS NULL
        AND vr.verification_type = 'id_check'
        AND vr.status = 'approved'
        AND (vr.expires_at IS NULL OR vr.expires_at > NOW())
  );

COMMIT;
