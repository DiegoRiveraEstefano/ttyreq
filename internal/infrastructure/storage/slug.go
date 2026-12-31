package storage

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/DiegoRiveraEstefano/ttyreq/internal/domain"
)

var nonSlugChars = regexp.MustCompile(`[^a-z0-9_-]+`)

// Slugify converts a human-readable name into a safe filesystem slug.
func Slugify(input string) string {
	s := strings.ToLower(strings.TrimSpace(input))
	s = strings.ReplaceAll(s, " ", "-")
	s = nonSlugChars.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-_")
	if s == "" {
		return "item"
	}
	return s
}

// ValidateSlug verifies that a slug contains no path separators or traversal segments.
func ValidateSlug(slug string) error {
	if slug == "" || slug == "." || slug == ".." || strings.ContainsAny(slug, `/\`) {
		return fmt.Errorf("%w: %q", domain.ErrInvalidPath, slug)
	}
	if strings.Contains(slug, "..") {
		return fmt.Errorf("%w: %q", domain.ErrInvalidPath, slug)
	}
	return nil
}

// ValidateRelPath verifies a slash-separated relative path cannot escape its root.
func ValidateRelPath(rel string) (string, error) {
	clean := strings.TrimSpace(strings.ReplaceAll(rel, "\\", "/"))
	clean = strings.Trim(clean, "/")
	if clean == "" {
		return "", nil
	}
	if strings.HasPrefix(clean, "/") {
		return "", fmt.Errorf("%w: absolute path not allowed: %q", domain.ErrInvalidPath, rel)
	}
	parts := strings.Split(clean, "/")
	for _, p := range parts {
		if p == "" || p == "." || p == ".." {
			return "", fmt.Errorf("%w: invalid segment in %q", domain.ErrInvalidPath, rel)
		}
	}
	return filepath.ToSlash(strings.Join(parts, "/")), nil
}
