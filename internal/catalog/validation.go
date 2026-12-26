package catalog

import (
	"fmt"
	"regexp"
	"strings"
)

// Validate checks catalog invariants. It is used by tests and is safe to call
// from tools that load user-supplied catalogs in the future.
func Validate() error {
	seen := map[string]bool{}
	categories := map[string]bool{}
	for _, c := range CategoryOrder {
		categories[c] = true
	}
	for _, d := range definitions {
		if d.ID == "" || strings.TrimSpace(d.Name) == "" {
			return fmt.Errorf("catalog entry has empty id or name: %q", d.ID)
		}
		if seen[d.ID] {
			return fmt.Errorf("duplicate tool id %q", d.ID)
		}
		seen[d.ID] = true
		if !categories[d.Category] {
			return fmt.Errorf("tool %q has unknown category %q", d.ID, d.Category)
		}
		for _, pattern := range d.RPMPatterns {
			if _, err := regexp.Compile(pattern); err != nil {
				return fmt.Errorf("tool %q RPM pattern %q: %w", d.ID, pattern, err)
			}
		}
		for _, pattern := range d.DEBPatterns {
			if _, err := regexp.Compile(pattern); err != nil {
				return fmt.Errorf("tool %q DEB pattern %q: %w", d.ID, pattern, err)
			}
		}
		for _, b := range d.Binaries {
			if b.Name == "" {
				return fmt.Errorf("tool %q has a binary with no name", d.ID)
			}
			expr := b.VersionRegex
			if expr == "" {
				expr = d.VersionRegex
			}
			if expr == "" {
				expr = defaultVersionPattern
			}
			if _, err := regexp.Compile(expr); err != nil {
				return fmt.Errorf("tool %q binary %q version regex: %w", d.ID, b.Name, err)
			}
		}
	}
	return nil
}
