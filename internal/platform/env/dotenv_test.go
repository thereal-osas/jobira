package env

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	content := "\uFEFF# comment\r\n" +
		"\r\n" +
		"DOTENV_PLAIN=postgres://u:p@localhost:5432/db?sslmode=disable\r\n" +
		"DOTENV_SPACES =  spaced value  \r\n" +
		"export DOTENV_EXPORTED=yes\r\n" +
		"DOTENV_DOUBLE=\"quoted # not a comment\"\r\n" +
		"DOTENV_SINGLE='single'\r\n" +
		"DOTENV_COMMENT=value # trailing comment\r\n" +
		"DOTENV_EMPTY=\r\n" +
		"DOTENV_SET=from-file\r\n"

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	keys := []string{"DOTENV_PLAIN", "DOTENV_SPACES", "DOTENV_EXPORTED", "DOTENV_DOUBLE", "DOTENV_SINGLE", "DOTENV_COMMENT", "DOTENV_EMPTY"}
	for _, key := range keys {
		_ = os.Unsetenv(key)
		t.Cleanup(func() { _ = os.Unsetenv(key) })
	}

	// Already set in the real environment, so the file must not override it.
	t.Setenv("DOTENV_SET", "from-shell")

	if err := LoadFile(path); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := map[string]string{
		"DOTENV_PLAIN":    "postgres://u:p@localhost:5432/db?sslmode=disable",
		"DOTENV_SPACES":   "spaced value",
		"DOTENV_EXPORTED": "yes",
		"DOTENV_DOUBLE":   "quoted # not a comment",
		"DOTENV_SINGLE":   "single",
		"DOTENV_COMMENT":  "value",
		"DOTENV_EMPTY":    "",
		"DOTENV_SET":      "from-shell",
	}

	for key, expected := range want {
		if got, ok := os.LookupEnv(key); !ok || got != expected {
			t.Errorf("%s = %q (set: %v), want %q", key, got, ok, expected)
		}
	}
}

func TestLoadFile_InvalidLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte("NOT A VARIABLE\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := LoadFile(path); err == nil {
		t.Fatal("expected an error for a line without =")
	}
}

func TestLoadDotenv_FindsFileInParentDirectory(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("DOTENV_PARENT=found\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	child := filepath.Join(root, "cmd", "api")
	if err := os.MkdirAll(child, 0o755); err != nil {
		t.Fatal(err)
	}

	t.Chdir(child)
	_ = os.Unsetenv("DOTENV_PARENT")
	t.Cleanup(func() { _ = os.Unsetenv("DOTENV_PARENT") })

	path, err := LoadDotenv()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if filepath.Base(path) != ".env" || os.Getenv("DOTENV_PARENT") != "found" {
		t.Fatalf("expected the parent .env to load, got path %q value %q", path, os.Getenv("DOTENV_PARENT"))
	}
}
