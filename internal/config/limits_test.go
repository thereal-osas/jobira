package config

import "testing"

func TestLoad_RateLimitDefaults(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("RATE_LIMIT_PER_MINUTE", "")
	t.Setenv("WEBHOOK_RATE_LIMIT_PER_MINUTE", "")
	t.Setenv("TRUSTED_PROXIES", "")
	t.Setenv("FRONTEND_URL", "")

	cfg := Load()

	if cfg.RateLimitPerMinute != 100 || cfg.WebhookRateLimitPerMinute != 300 {
		t.Fatalf("unexpected defaults: %d, %d", cfg.RateLimitPerMinute, cfg.WebhookRateLimitPerMinute)
	}

	if len(cfg.TrustedProxies) != 0 || cfg.FrontendURL != "" {
		t.Fatalf("expected no proxies and no frontend URL, got %v %q", cfg.TrustedProxies, cfg.FrontendURL)
	}
}

func TestLoad_RateLimitAndProxyValues(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("RATE_LIMIT_PER_MINUTE", "250")
	t.Setenv("WEBHOOK_RATE_LIMIT_PER_MINUTE", "900")
	t.Setenv("TRUSTED_PROXIES", "10.0.0.0/8, 192.0.2.1")
	t.Setenv("FRONTEND_URL", "https://jobira.co.uk/")

	cfg := Load()

	if cfg.RateLimitPerMinute != 250 || cfg.WebhookRateLimitPerMinute != 900 {
		t.Fatalf("unexpected limits: %d, %d", cfg.RateLimitPerMinute, cfg.WebhookRateLimitPerMinute)
	}

	if len(cfg.TrustedProxies) != 2 || cfg.TrustedProxies[1] != "192.0.2.1" {
		t.Fatalf("unexpected proxies: %v", cfg.TrustedProxies)
	}

	if cfg.FrontendURL != "https://jobira.co.uk" {
		t.Fatalf("expected trailing slash trimmed, got %q", cfg.FrontendURL)
	}
}

func TestLoad_InvalidRateLimitPanics(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("RATE_LIMIT_PER_MINUTE", "lots")

	defer func() {
		if recover() == nil {
			t.Fatal("expected panic for invalid RATE_LIMIT_PER_MINUTE")
		}
	}()

	Load()
}
