package gwas

import (
	"testing"

	"github.com/tamnd/any-cli/kit"
)

// These tests are offline: they exercise the URI driver's pure string functions
// and the host wiring (mint, resolve), which need no network. The client's
// HTTP behaviour is covered in gwas_test.go.

func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "gwas" {
		t.Errorf("Scheme = %q, want gwas", info.Scheme)
	}
	if len(info.Hosts) == 0 || info.Hosts[0] != Host {
		t.Errorf("Hosts = %v, want [%s]", info.Hosts, Host)
	}
	if info.Identity.Binary != "gwas" {
		t.Errorf("Identity.Binary = %q, want gwas", info.Identity.Binary)
	}
}

func TestClassify(t *testing.T) {
	typ, id, err := Domain{}.Classify("GCST000854")
	if err != nil {
		t.Fatalf("Classify: unexpected error: %v", err)
	}
	if typ != "study" {
		t.Errorf("type = %q, want study", typ)
	}
	if id != "GCST000854" {
		t.Errorf("id = %q, want GCST000854", id)
	}
}

func TestClassifyEmpty(t *testing.T) {
	_, _, err := Domain{}.Classify("")
	if err == nil {
		t.Error("Classify(\"\") should return an error")
	}
	_, _, err = Domain{}.Classify("   ")
	if err == nil {
		t.Error("Classify(whitespace) should return an error")
	}
}

func TestLocate(t *testing.T) {
	got, err := Domain{}.Locate("study", "GCST000854")
	want := "https://www.ebi.ac.uk/gwas/study/GCST000854"
	if err != nil {
		t.Fatalf("Locate: unexpected error: %v", err)
	}
	if got != want {
		t.Errorf("Locate = %q, want %q", got, want)
	}
}

func TestLocateUnknown(t *testing.T) {
	_, err := Domain{}.Locate("page", "GCST000854")
	if err == nil {
		t.Error("Locate with unknown type should return an error")
	}
}

// TestHostWiring mounts the driver in a kit Host and checks the round trip:
// a record mints to its URI, and a bare id resolves back to the same URI.
// The init in domain.go registers the domain, so kit.Open finds it.
func TestHostWiring(t *testing.T) {
	h, err := kit.Open()
	if err != nil {
		t.Fatal(err)
	}

	s := &Study{
		ID:    "GCST000854",
		Trait: "suicide attempts in mood disorder",
	}
	u, err := h.Mint(s)
	if err != nil {
		t.Fatalf("Mint: %v", err)
	}
	if want := "gwas://study/GCST000854"; u.String() != want {
		t.Errorf("Mint = %q, want %q", u.String(), want)
	}

	got, err := h.ResolveOn("gwas", "GCST000855")
	if err != nil || got.String() != "gwas://study/GCST000855" {
		t.Errorf("ResolveOn = (%q, %v), want gwas://study/GCST000855", got.String(), err)
	}
}
