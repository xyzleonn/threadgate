// Package blocker keeps the choices for the DNS blocklist. The panel has no
// rights over Unbound: it writes a request file, a root job on the server
// applies it (deploy/server/blocklist.sh) and answers in a status file.
package blocker

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	ErrNotInstalled  = errors.New("blocker: not installed")
	ErrInvalidDomain = errors.New("blocker: invalid domain")
	ErrTooMany       = errors.New("blocker: too many exceptions")
	ErrUnknownList   = errors.New("blocker: unknown list")
	ErrPauseLength   = errors.New("blocker: unsupported pause length")
)

// PauseMinutes is the one length the app and the panel offer.
const PauseMinutes = 10

// MaxExceptions keeps the request well below what the root job reads.
const MaxExceptions = 200

// List is one source. The ids match those in blocklist.sh.
type List struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
}

var sources = []List{
	{ID: "ublock", Name: "uBlock Werbung und Tracker"},
	{ID: "badware", Name: "uBlock Badware (Malware, Betrug)"},
	{ID: "easylist", Name: "EasyList (Werbung)"},
	{ID: "easyprivacy", Name: "EasyPrivacy (Tracking)"},
	{ID: "peterlowe", Name: "Peter Lowe (Werbeserver)"},
	{ID: "urlhaus", Name: "URLhaus (Malware)"},
}

// State is what the app shows.
type State struct {
	Installed bool       `json:"installed"`
	Count     int        `json:"count"`
	UpdatedAt *time.Time `json:"updatedAt"`
	Pending   bool       `json:"pending"`
	Failed    bool       `json:"failed"`
	// Set while nothing is blocked because someone asked for a break.
	PausedUntil *time.Time `json:"pausedUntil"`
	Allow       []string   `json:"allow"`
	Lists       []List     `json:"lists"`
}

type Store struct {
	request, status, conf string
	mu                    sync.Mutex
}

// New takes the request file, the status file and the Unbound config the root
// job writes. The downloaded lists sit in "lists" next to the status file.
func New(request, status, conf string) *Store {
	return &Store{request: request, status: status, conf: conf}
}

type request struct {
	rev, refresh int
	pause        int // unix time, 0 for none
	off, allow   []string
}

func (s *Store) State() (State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	req, err := s.read()
	if err != nil {
		return State{}, err
	}
	return s.state(req)
}

// Save replaces the exceptions and the switched-off lists.
func (s *Store) Save(allow, disabled []string) (State, error) {
	domains := []string{}
	for _, raw := range allow {
		d, ok := Domain(raw)
		if !ok {
			return State{}, fmt.Errorf("%w: %q", ErrInvalidDomain, raw)
		}
		domains = append(domains, d)
	}
	slices.Sort(domains)
	domains = slices.Compact(domains)
	if len(domains) > MaxExceptions {
		return State{}, ErrTooMany
	}
	for _, id := range disabled {
		if !slices.ContainsFunc(sources, func(l List) bool { return l.ID == id }) {
			return State{}, ErrUnknownList
		}
	}
	off := slices.Clone(disabled)
	slices.Sort(off)
	off = slices.Compact(off)
	return s.change(func(r *request) { r.allow, r.off = domains, off })
}

// Refresh asks for the lists to be downloaded again now.
func (s *Store) Refresh() (State, error) {
	return s.change(func(r *request) { r.refresh++ })
}

var domainPattern = regexp.MustCompile(`^([a-z0-9_]([a-z0-9_-]*[a-z0-9_])?\.)+[a-z][a-z0-9-]*[a-z0-9]$`)

// Domain takes what someone types or pastes, also a whole address.
func Domain(raw string) (string, bool) {
	d := strings.ToLower(strings.TrimSpace(raw))
	if _, rest, ok := strings.Cut(d, "://"); ok {
		d = rest
	}
	if i := strings.IndexAny(d, "/?#:"); i >= 0 {
		d = d[:i]
	}
	d = strings.TrimSuffix(strings.TrimPrefix(d, "*."), ".")
	return d, len(d) <= 253 && domainPattern.MatchString(d)
}

func (s *Store) change(edit func(*request)) (State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	status, err := s.values()
	if err != nil {
		return State{}, err
	}
	if status == nil {
		return State{}, ErrNotInstalled
	}
	req, err := s.read()
	if err != nil {
		return State{}, err
	}
	edit(&req)
	// Above both, in case the request file was lost.
	req.rev = max(req.rev, atoi(status["rev"])) + 1
	if err := s.write(req); err != nil {
		return State{}, err
	}
	return s.state(req)
}

func (s *Store) read() (request, error) {
	var r request
	data, err := os.ReadFile(s.request)
	if errors.Is(err, fs.ErrNotExist) {
		return r, nil
	}
	if err != nil {
		return r, err
	}
	for line := range strings.Lines(string(data)) {
		key, value, _ := strings.Cut(strings.TrimSpace(line), " ")
		switch key {
		case "rev":
			r.rev = atoi(value)
		case "refresh":
			r.refresh = atoi(value)
		case "pause":
			r.pause = atoi(value)
		case "off":
			r.off = append(r.off, value)
		case "allow":
			r.allow = append(r.allow, value)
		}
	}
	return r, nil
}

// write replaces the file in one step, so the root job never reads half of it.
func (s *Store) write(r request) error {
	var b strings.Builder
	fmt.Fprintf(&b, "rev %d\nrefresh %d\n", r.rev, r.refresh)
	if r.pause > 0 {
		fmt.Fprintf(&b, "pause %d\n", r.pause)
	}
	for _, id := range r.off {
		fmt.Fprintf(&b, "off %s\n", id)
	}
	for _, d := range r.allow {
		fmt.Fprintf(&b, "allow %s\n", d)
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.request), ".blocklist-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // gone already after the rename
	_, err = tmp.WriteString(b.String())
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.request)
}

// values returns the status file, or nil if the blocker is not installed.
func (s *Store) values() (map[string]string, error) {
	data, err := os.ReadFile(s.status)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	v := map[string]string{}
	for line := range strings.Lines(string(data)) {
		key, value, _ := strings.Cut(strings.TrimSpace(line), " ")
		v[key] = value
	}
	return v, nil
}

func (s *Store) state(req request) (State, error) {
	status, err := s.values()
	if err != nil {
		return State{}, err
	}
	st := State{Allow: append([]string{}, req.allow...), Lists: slices.Clone(sources)}
	for i := range st.Lists {
		st.Lists[i].Enabled = !slices.Contains(req.off, st.Lists[i].ID)
	}
	if status == nil {
		return st, nil
	}
	st.Installed = true
	st.Count = atoi(status["count"])
	st.Pending = atoi(status["rev"]) < req.rev
	st.Failed = !st.Pending && status["state"] == "failed"
	if unix := atoi(status["updated"]); unix > 0 {
		at := time.Unix(int64(unix), 0).UTC()
		st.UpdatedAt = &at
	}
	if until := atoi(status["paused"]); int64(until) > time.Now().Unix() {
		at := time.Unix(int64(until), 0).UTC()
		st.PausedUntil = &at
	}
	return st, nil
}

// Pause stops blocking for PauseMinutes; 0 ends the pause.
func (s *Store) Pause(minutes int) (State, error) {
	if minutes != 0 && minutes != PauseMinutes {
		return State{}, ErrPauseLength
	}
	return s.change(func(r *request) {
		r.pause = 0
		if minutes > 0 {
			r.pause = int(time.Now().Unix()) + minutes*60
		}
	})
}

func atoi(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return 0
	}
	return n
}
