package gwas

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// newTestClient builds a Client pointing at srv with pacing disabled.
func newTestClient(srv *httptest.Server) *Client {
	cfg := DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	cfg.Retries = 0
	cfg.Timeout = 5 * time.Second
	return NewClientWithConfig(cfg)
}

func TestSearchStudies(t *testing.T) {
	studies := []wireStudy{
		{
			AccessionID:  "GCST000854",
			DiseaseTrait: wireTrait{Trait: "suicide attempts in mood disorder"},
			PublicationInfo: wirePubInfo{
				PubMedID: "21041247",
				Date:     "2010-11-01",
				Journal:  "Am J Psychiatry",
				Title:    "Genome-wide association study of suicide attempts",
				Author:   wireAuthor{Fullname: "Perlis RH"},
			},
			InitialSample: "1,201 European ancestry cases",
			SnpCount:      2578,
		},
		{
			AccessionID:  "GCST000855",
			DiseaseTrait: wireTrait{Trait: "type 2 diabetes"},
			PublicationInfo: wirePubInfo{
				PubMedID: "17463246",
				Date:     "2007-05-01",
				Journal:  "Nature",
				Title:    "Genome-wide association analysis of type 2 diabetes",
				Author:   wireAuthor{Fullname: "Scott LJ"},
			},
			InitialSample: "1,464 European ancestry cases",
			SnpCount:      385540,
		},
	}

	resp := wireStudiesResp{
		Embedded: wireStudiesEmbedded{Studies: studies},
		Page:     wirePageInfo{Size: 2, TotalElements: 217186, TotalPages: 10860, Number: 0},
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/studies" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		b, _ := json.Marshal(resp)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(b)
	}))
	defer srv.Close()

	c := newTestClient(srv)
	got, total, err := c.SearchStudies(context.Background(), 2, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 217186 {
		t.Errorf("total = %d, want 217186", total)
	}
	if len(got) != 2 {
		t.Fatalf("len(studies) = %d, want 2", len(got))
	}
	if got[0].ID != "GCST000854" {
		t.Errorf("studies[0].ID = %q, want GCST000854", got[0].ID)
	}
	if got[0].Trait != "suicide attempts in mood disorder" {
		t.Errorf("studies[0].Trait = %q", got[0].Trait)
	}
	if got[1].ID != "GCST000855" {
		t.Errorf("studies[1].ID = %q, want GCST000855", got[1].ID)
	}
	if got[1].Trait != "type 2 diabetes" {
		t.Errorf("studies[1].Trait = %q", got[1].Trait)
	}
}

func TestGetStudy(t *testing.T) {
	w := wireStudy{
		AccessionID:  "GCST000854",
		DiseaseTrait: wireTrait{Trait: "suicide attempts in mood disorder"},
		PublicationInfo: wirePubInfo{
			PubMedID: "21041247",
			Journal:  "Am J Psychiatry",
			Title:    "Genome-wide association study of suicide attempts",
			Author:   wireAuthor{Fullname: "Perlis RH"},
		},
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w2 http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/studies/GCST000854" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		b, _ := json.Marshal(w)
		w2.Header().Set("Content-Type", "application/json")
		_, _ = w2.Write(b)
	}))
	defer srv.Close()

	c := newTestClient(srv)
	s, err := c.GetStudy(context.Background(), "GCST000854")
	if err != nil {
		t.Fatal(err)
	}
	if s.ID != "GCST000854" {
		t.Errorf("ID = %q, want GCST000854", s.ID)
	}
	if s.PubMedID != "21041247" {
		t.Errorf("PubMedID = %q, want 21041247", s.PubMedID)
	}
}

func TestGetCount(t *testing.T) {
	resp := wireStudiesResp{
		Embedded: wireStudiesEmbedded{Studies: []wireStudy{{AccessionID: "GCST000001"}}},
		Page:     wirePageInfo{Size: 1, TotalElements: 1142122, TotalPages: 1142122, Number: 0},
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/studies" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if r.URL.Query().Get("size") != "1" {
			t.Errorf("size = %q, want 1", r.URL.Query().Get("size"))
		}
		b, _ := json.Marshal(resp)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(b)
	}))
	defer srv.Close()

	c := newTestClient(srv)
	n, err := c.GetCount(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if n != 1142122 {
		t.Errorf("GetCount = %d, want 1142122", n)
	}
}

func TestRetryOn503(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		resp := wireStudiesResp{
			Embedded: wireStudiesEmbedded{Studies: []wireStudy{{
				AccessionID:  "GCST000001",
				DiseaseTrait: wireTrait{Trait: "height"},
			}}},
			Page: wirePageInfo{TotalElements: 1},
		}
		b, _ := json.Marshal(resp)
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, string(b))
	}))
	defer srv.Close()

	cfg := DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	cfg.Retries = 5
	cfg.Timeout = 5 * time.Second
	c := NewClientWithConfig(cfg)

	start := time.Now()
	studies, _, err := c.SearchStudies(context.Background(), 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if hits != 3 {
		t.Errorf("server saw %d hits, want 3", hits)
	}
	if len(studies) != 1 {
		t.Fatalf("len(studies) = %d, want 1", len(studies))
	}
	if time.Since(start) < 500*time.Millisecond {
		t.Error("retries did not back off")
	}
}

func TestBackoff(t *testing.T) {
	c := NewClient()
	if got := c.backoff(1); got != 500*time.Millisecond {
		t.Errorf("backoff(1) = %v, want 500ms", got)
	}
	if got := c.backoff(10); got != 5*time.Second {
		t.Errorf("backoff(10) = %v, want 5s", got)
	}
}
