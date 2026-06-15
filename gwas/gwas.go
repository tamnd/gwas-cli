// Package gwas is the library behind the gwas command line:
// the HTTP client, request shaping, and the typed data models for the
// NHGRI-EBI GWAS Catalog.
//
// The Client here is the spine every command shares. It sets a real
// User-Agent, paces requests so a busy session stays polite, and retries the
// transient failures (429 and 5xx) that any public API throws under load.
package gwas

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Host is the GWAS Catalog host, used for URI resolution and the domain Hosts list.
const Host = "www.ebi.ac.uk"

// baseURL is the GWAS Catalog REST API root every request is built from.
const baseURL = "https://www.ebi.ac.uk/gwas/rest/api"

// Config carries the tunable parameters for the GWAS Catalog client.
type Config struct {
	BaseURL   string
	Rate      time.Duration
	Retries   int
	Timeout   time.Duration
	UserAgent string
}

// DefaultConfig returns a Config with sensible defaults for the GWAS Catalog REST API.
func DefaultConfig() Config {
	return Config{
		BaseURL:   baseURL,
		Rate:      500 * time.Millisecond,
		Retries:   3,
		Timeout:   30 * time.Second,
		UserAgent: "gwas-cli/0.1.0 (github.com/tamnd/gwas-cli)",
	}
}

// Client talks to the GWAS Catalog REST API over HTTP.
type Client struct {
	cfg  Config
	http *http.Client
	last time.Time
}

// NewClient returns a Client with the default config.
func NewClient() *Client {
	return NewClientWithConfig(DefaultConfig())
}

// NewClientWithConfig returns a Client using the given config.
func NewClientWithConfig(cfg Config) *Client {
	if cfg.BaseURL == "" {
		cfg.BaseURL = baseURL
	}
	return &Client{
		cfg:  cfg,
		http: &http.Client{Timeout: cfg.Timeout},
	}
}

// Get fetches rawURL and returns the response body, pacing and retrying.
func (c *Client) Get(ctx context.Context, rawURL string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.cfg.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(c.backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, rawURL)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", rawURL, lastErr)
}

func (c *Client) do(ctx context.Context, rawURL string) (body []byte, retry bool, err error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.cfg.UserAgent)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

// pace blocks until at least Rate has passed since the previous request.
func (c *Client) pace() {
	if c.cfg.Rate <= 0 {
		return
	}
	if wait := c.cfg.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func (c *Client) backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}

// --- wire types (unexported) ---

type wireTrait struct {
	Trait string `json:"trait"`
}

type wireAuthor struct {
	Fullname string `json:"fullname"`
}

type wirePubInfo struct {
	PubMedID string     `json:"pubmedId"`
	Date     string     `json:"publicationDate"`
	Journal  string     `json:"publication"`
	Title    string     `json:"title"`
	Author   wireAuthor `json:"author"`
}

type wirePlatform struct {
	Manufacturer string `json:"manufacturer"`
}

type wireStudy struct {
	AccessionID     string        `json:"accessionId"`
	DiseaseTrait    wireTrait     `json:"diseaseTrait"`
	PublicationInfo wirePubInfo   `json:"publicationInfo"`
	InitialSample   string        `json:"initialSampleSize"`
	ReplSample      string        `json:"replicationSampleSize"`
	SnpCount        int           `json:"snpCount"`
	Platforms       []wirePlatform `json:"platforms"`
}

type wireStudiesEmbedded struct {
	Studies []wireStudy `json:"studies"`
}

type wirePageInfo struct {
	Size          int `json:"size"`
	TotalElements int `json:"totalElements"`
	TotalPages    int `json:"totalPages"`
	Number        int `json:"number"`
}

type wireStudiesResp struct {
	Embedded wireStudiesEmbedded `json:"_embedded"`
	Page     wirePageInfo        `json:"page"`
}

// --- public output types ---

// Study is a single GWAS Catalog study record.
type Study struct {
	ID            string `json:"id"                   kit:"id"` // accessionId like GCST000854
	Trait         string `json:"trait,omitempty"`
	PubMedID      string `json:"pubmed_id,omitempty"`
	Title         string `json:"title,omitempty"`
	Journal       string `json:"journal,omitempty"`
	Author        string `json:"author,omitempty"`
	Date          string `json:"date,omitempty"`
	InitialSample string `json:"initial_sample,omitempty"`
	SnpCount      int    `json:"snp_count,omitempty"`
}

// Count holds the total number of studies in the GWAS Catalog.
type Count struct {
	Label string `json:"label" kit:"id"`
	Total int    `json:"total"`
}

// --- client methods ---

// SearchStudies returns up to limit studies starting at the given page offset.
// It also returns the total number of studies available.
func (c *Client) SearchStudies(ctx context.Context, limit, offset int) ([]*Study, int, error) {
	if limit <= 0 {
		limit = 10
	}
	u := fmt.Sprintf("%s/studies?size=%d&page=%d", c.cfg.BaseURL, limit, offset)
	body, err := c.Get(ctx, u)
	if err != nil {
		return nil, 0, err
	}
	var resp wireStudiesResp
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, 0, fmt.Errorf("studies parse: %w", err)
	}
	out := make([]*Study, 0, len(resp.Embedded.Studies))
	for _, w := range resp.Embedded.Studies {
		out = append(out, studyFromWire(w))
	}
	return out, resp.Page.TotalElements, nil
}

// GetStudy fetches a single study by its GWAS Catalog accession ID (e.g. GCST000854).
func (c *Client) GetStudy(ctx context.Context, accessionID string) (*Study, error) {
	u := fmt.Sprintf("%s/studies/%s", c.cfg.BaseURL, accessionID)
	body, err := c.Get(ctx, u)
	if err != nil {
		return nil, err
	}
	var w wireStudy
	if err := json.Unmarshal(body, &w); err != nil {
		return nil, fmt.Errorf("study parse: %w", err)
	}
	return studyFromWire(w), nil
}

// GetCount returns the total number of studies in the GWAS Catalog.
func (c *Client) GetCount(ctx context.Context) (int, error) {
	u := fmt.Sprintf("%s/studies?size=1&page=0", c.cfg.BaseURL)
	body, err := c.Get(ctx, u)
	if err != nil {
		return 0, err
	}
	var resp wireStudiesResp
	if err := json.Unmarshal(body, &resp); err != nil {
		return 0, fmt.Errorf("count parse: %w", err)
	}
	return resp.Page.TotalElements, nil
}

// --- helpers ---

func studyFromWire(w wireStudy) *Study {
	return &Study{
		ID:            w.AccessionID,
		Trait:         w.DiseaseTrait.Trait,
		PubMedID:      w.PublicationInfo.PubMedID,
		Title:         w.PublicationInfo.Title,
		Journal:       w.PublicationInfo.Journal,
		Author:        w.PublicationInfo.Author.Fullname,
		Date:          w.PublicationInfo.Date,
		InitialSample: w.InitialSample,
		SnpCount:      w.SnpCount,
	}
}
