package api

import (
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"schleuse/internal/blocker"
)

func (h *harness) blocker(method, path string, body any) blocker.State {
	h.t.Helper()
	var st blocker.State
	if err := json.Unmarshal(h.expect(method, path, body, http.StatusOK), &st); err != nil {
		h.t.Fatal(err)
	}
	return st
}

func (h *harness) writeBlockerStatus(text string) {
	h.t.Helper()
	if err := os.WriteFile(h.blockerStatus, []byte(text), 0o600); err != nil {
		h.t.Fatal(err)
	}
}

func (h *harness) blockerRequestText() string {
	h.t.Helper()
	b, err := os.ReadFile(h.blockerRequest)
	if err != nil {
		h.t.Fatal(err)
	}
	return string(b)
}

func TestBlockerNeedsSession(t *testing.T) {
	h := newHarness(t)
	h.expect("GET", "/api/blocker", nil, http.StatusUnauthorized)
}

func TestBlockerNotInstalled(t *testing.T) {
	h := newHarness(t)
	h.login()
	st := h.blocker("GET", "/api/blocker", nil)
	if st.Installed || st.Pending || len(st.Lists) != 6 {
		t.Fatalf("unexpected state: %+v", st)
	}
	b := h.expect("PUT", "/api/blocker", `{"allow":["shop.example"],"disabled":[]}`, http.StatusConflict)
	if errCode(b) != "blocker_missing" {
		t.Fatalf("code %q", errCode(b))
	}
}

func TestBlockerSavesExceptionsAndLists(t *testing.T) {
	h := newHarness(t)
	h.login()
	h.writeBlockerStatus("state ok\ncount 98355\nrev 0\nrefresh 0\nupdated 1797500000\n")

	st := h.blocker("PUT", "/api/blocker",
		`{"allow":["HTTPS://Shop.Example/cart?a=1"," *.cdn.example. ","shop.example"],"disabled":["easylist"]}`)
	if want := []string{"cdn.example", "shop.example"}; !slices.Equal(st.Allow, want) {
		t.Fatalf("allow %v, want %v", st.Allow, want)
	}
	if !st.Installed || !st.Pending || st.Count != 98355 || st.UpdatedAt == nil {
		t.Fatalf("unexpected state: %+v", st)
	}
	for _, l := range st.Lists {
		if l.Enabled == (l.ID == "easylist") {
			t.Fatalf("list %s enabled=%v", l.ID, l.Enabled)
		}
	}
	want := "rev 1\nrefresh 0\noff easylist\nallow cdn.example\nallow shop.example\n"
	if got := h.blockerRequestText(); got != want {
		t.Fatalf("request %q, want %q", got, want)
	}

	// The server's job has caught up, then failed on the next change.
	h.writeBlockerStatus("state ok\ncount 90000\nrev 1\n")
	if st = h.blocker("GET", "/api/blocker", nil); st.Pending || st.Failed {
		t.Fatalf("still pending: %+v", st)
	}
	st = h.blocker("POST", "/api/blocker/refresh", nil)
	if got := h.blockerRequestText(); !strings.HasPrefix(got, "rev 2\nrefresh 1\noff easylist\n") {
		t.Fatalf("request %q", got)
	}
	h.writeBlockerStatus("state failed\ncount 90000\nrev 2\n")
	if st = h.blocker("GET", "/api/blocker", nil); st.Pending || !st.Failed {
		t.Fatalf("failure not reported: %+v", st)
	}
}

func TestBlockerRejectsBadInput(t *testing.T) {
	h := newHarness(t)
	h.login()
	h.writeBlockerStatus("state ok\ncount 1\nrev 0\n")
	for body, code := range map[string]string{
		`{"allow":["not a domain"],"disabled":[]}`:      "invalid_domain",
		`{"allow":["localhost"],"disabled":[]}`:         "invalid_domain",
		`{"allow":["a.example\nrev 99"],"disabled":[]}`: "invalid_domain",
		`{"allow":[],"disabled":["evil"]}`:              "invalid_list",
	} {
		b := h.expect("PUT", "/api/blocker", body, http.StatusBadRequest)
		if errCode(b) != code {
			t.Errorf("%s: code %q, want %q", body, errCode(b), code)
		}
	}
	if _, err := os.Stat(h.blockerRequest); !os.IsNotExist(err) {
		t.Fatal("a rejected change was written")
	}
}
