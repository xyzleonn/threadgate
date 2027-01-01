package blocker

import (
	"bufio"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Result says what the active blocklist does with one name.
type Result struct {
	Domain  string `json:"domain"`
	Blocked bool   `json:"blocked"`
	// The blocked domain that covers it, e.g. a parent domain.
	Rule string `json:"rule,omitempty"`
	// Names of the lists that block this rule.
	Lists []string `json:"lists"`
	// One of your exceptions covers the name.
	Allowed bool `json:"allowed"`
}

// Check reads what Unbound was actually given, so it needs no query log.
func (s *Store) Check(raw string) (Result, error) {
	domain, ok := Domain(raw)
	if !ok {
		return Result{}, ErrInvalidDomain
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	req, err := s.read()
	if err != nil {
		return Result{}, err
	}
	res := Result{Domain: domain, Lists: []string{}}
	names := parents(domain)
	res.Allowed = slices.ContainsFunc(names, func(n string) bool { return slices.Contains(req.allow, n) })

	// As in Unbound, the most specific zone decides.
	zones := map[string]bool{} // name -> blocked
	err = eachLine(s.conf, func(line string) bool {
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), `local-zone: "`)
		if !ok {
			return true
		}
		name, kind, _ := strings.Cut(rest, `." `)
		if slices.Contains(names, name) {
			zones[name] = kind == "always_nxdomain"
		}
		return true
	})
	if err != nil {
		return Result{}, err
	}
	for _, name := range names {
		if blocked, found := zones[name]; found {
			if blocked {
				res.Blocked, res.Rule = true, name
			}
			break
		}
	}
	if !res.Blocked {
		return res, nil
	}
	for _, list := range sources {
		found, err := s.listNames(list.ID, res.Rule)
		if err != nil {
			return Result{}, err
		}
		if found {
			res.Lists = append(res.Lists, list.Name)
		}
	}
	return res, nil
}

// listNames reports whether one of the list's cached files blocks the domain.
// The forms match what blocklist.sh takes over.
func (s *Store) listNames(id, domain string) (bool, error) {
	files, err := filepath.Glob(filepath.Join(filepath.Dir(s.status), "lists", id+".*"))
	if err != nil {
		return false, err
	}
	rule := "||" + domain + "^"
	found := false
	for _, file := range files {
		err := eachLine(file, func(line string) bool {
			// Skip comments, cosmetic rules, and other lines before lowercasing.
			if strings.HasPrefix(line, "||") {
				line = strings.ToLower(strings.TrimRight(line, "\r"))
				if opts, ok := strings.CutPrefix(line, rule); ok {
					if opts == "" || opts == "$all" || opts == "$doc" || opts == "$document" {
						found = true
						return false
					}
				}
				return true
			}
			if strings.HasPrefix(line, "0.0.0.0") || strings.HasPrefix(line, "127.0.0.1") {
				line = strings.ToLower(strings.TrimRight(line, "\r"))
				if f := strings.Fields(line); len(f) == 2 && (f[0] == "0.0.0.0" || f[0] == "127.0.0.1") && f[1] == domain {
					found = true
					return false
				}
			}
			return true
		})
		if err != nil {
			return false, err
		}
		if found {
			return true, nil
		}
	}
	return false, nil
}

// parents is the name itself and every domain above it.
func parents(domain string) []string {
	names := []string{domain}
	for {
		_, rest, ok := strings.Cut(domain, ".")
		if !ok {
			return names
		}
		domain = rest
		names = append(names, domain)
	}
}

// eachLine treats a missing file as empty and stops early when fn returns false.
func eachLine(path string, fn func(string) bool) error {
	file, err := os.Open(path) //nolint:gosec // paths come from the server's own flags
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	lines := bufio.NewScanner(file)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		if !fn(lines.Text()) {
			return nil
		}
	}
	return lines.Err()
}
