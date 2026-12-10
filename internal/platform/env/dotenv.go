package env

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// LoadDotenv reads the nearest .env file, starting in the working directory
// and walking up through its parents, and sets each variable that isn't
// already set. Real environment variables always win, so production and CI
// are unaffected. It returns the path it loaded, or "" when there is no file.
func LoadDotenv() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}

	for {
		path := filepath.Join(dir, ".env")

		info, err := os.Stat(path)
		if err == nil && !info.IsDir() {
			return path, LoadFile(path)
		}

		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			return "", nil
		}

		dir = parent
	}
}

// LoadFile sets the variables in a .env file that aren't already set.
// It understands KEY=value, optional "export " prefixes, single or double
// quotes, blank lines, and # comments.
func LoadFile(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	lineNumber := 0

	for scanner.Scan() {
		lineNumber++

		key, value, ok, err := parseLine(scanner.Text())
		if err != nil {
			return fmt.Errorf("%s line %d: %w", path, lineNumber, err)
		}

		if !ok {
			continue
		}

		if _, exists := os.LookupEnv(key); exists {
			continue
		}

		if err := os.Setenv(key, value); err != nil {
			return err
		}
	}

	return scanner.Err()
}

func parseLine(line string) (key string, value string, ok bool, err error) {
	line = strings.TrimSpace(strings.TrimPrefix(line, "\uFEFF"))
	if line == "" || strings.HasPrefix(line, "#") {
		return "", "", false, nil
	}

	line = strings.TrimSpace(strings.TrimPrefix(line, "export "))

	key, value, found := strings.Cut(line, "=")
	if !found {
		return "", "", false, errors.New("expected KEY=value")
	}

	key = strings.TrimSpace(key)
	if key == "" || strings.ContainsAny(key, " \t") {
		return "", "", false, fmt.Errorf("invalid variable name %q", key)
	}

	value = strings.TrimSpace(value)

	if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') {
		quote := value[0]
		if end := strings.IndexByte(value[1:], quote); end >= 0 {
			value = value[1 : end+1]
			if quote == '"' {
				value = strings.NewReplacer(`\n`, "\n", `\"`, `"`).Replace(value)
			}

			return key, value, true, nil
		}
	}

	// Unquoted values may end with a comment: KEY=value # note
	if i := strings.Index(value, " #"); i >= 0 {
		value = strings.TrimSpace(value[:i])
	}

	return key, value, true, nil
}
