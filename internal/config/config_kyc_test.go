package config

import "testing"

func TestLoad_KYCS3BucketConfigured(t *testing.T) {
	t.Setenv("KYC_S3_BUCKET", "jobira-kyc-private-test")

	cfg := Load()

	if cfg.KYCS3Bucket != "jobira-kyc-private-test" {
		t.Fatalf("unexpected KYC bucket: %q", cfg.KYCS3Bucket)
	}
}

func TestLoad_KYCS3BucketTrimmed(t *testing.T) {
	t.Setenv("KYC_S3_BUCKET", "  jobira-kyc-private-test  ")

	cfg := Load()

	if cfg.KYCS3Bucket != "jobira-kyc-private-test" {
		t.Fatalf("KYC bucket was not trimmed: %q", cfg.KYCS3Bucket)
	}
}
