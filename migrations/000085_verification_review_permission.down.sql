BEGIN;

DELETE FROM restricted_administrator_permissions
WHERE permission = 'verifications.review';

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
        'analytics.operations.read'
    ));

COMMIT;
