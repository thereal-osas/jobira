DROP TRIGGER IF EXISTS trg_enqueue_job_alert_publication
ON jobs;

DROP FUNCTION IF EXISTS enqueue_job_alert_publication();

DROP TABLE IF EXISTS job_alert_outbox;
