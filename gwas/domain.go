package gwas

import (
	"context"
	"strings"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

// domain.go exposes the GWAS Catalog as a kit Domain: a driver that a
// multi-domain host (ant) enables with a single blank import,
//
//	import _ "github.com/tamnd/gwas-cli/gwas"
//
// exactly as a database/sql program enables a driver with `import _
// "github.com/lib/pq"`. The init below registers it; the host then dereferences
// gwas:// URIs by routing to the operations Register installs. The same
// Domain also builds the standalone gwas binary (see cmd/gwas/main.go), so the
// binary and a host share one source of truth.
func init() { kit.Register(Domain{}) }

// Domain is the GWAS Catalog driver. It carries no state; the per-run client
// is built by the factory Register hands kit.
type Domain struct{}

// Info describes the scheme, the hostnames a pasted link is matched against, and
// the identity reused for the binary's help and version.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "gwas",
		Hosts:  []string{Host},
		Identity: kit.Identity{
			Binary: "gwas",
			Short:  "Read public NHGRI-EBI GWAS Catalog records.",
			Long: `Read public NHGRI-EBI GWAS Catalog records.

gwas reads from the GWAS Catalog REST API (217k+ studies) over plain HTTPS,
shapes it into clean records, and prints output that pipes into the rest of your
tools. No API key required.`,
			Site: Host,
			Repo: "https://github.com/tamnd/gwas-cli",
		},
	}
}

// Register installs the client factory and every operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	// recent: list recent GWAS Catalog studies (paginated).
	kit.Handle(app, kit.OpMeta{Name: "recent", Group: "read", List: true,
		Summary: "List recent GWAS Catalog studies"}, listStudies)

	// study: fetch a single study by accession ID.
	kit.Handle(app, kit.OpMeta{Name: "study", Group: "read", Single: true,
		Summary: "Fetch a GWAS study by accession ID", URIType: "study", Resolver: true,
		Args: []kit.Arg{{Name: "accession", Help: "GWAS study accession ID (e.g. GCST000854)"}}}, getStudy)

	// count: show the total number of GWAS studies.
	kit.Handle(app, kit.OpMeta{Name: "count", Group: "read", Single: true,
		Summary: "Show total GWAS study count"}, getCount)
}

// newClient builds the GWAS Catalog client from the host-resolved config.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	gcfg := DefaultConfig()
	if cfg.UserAgent != "" {
		gcfg.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		gcfg.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		gcfg.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		gcfg.Timeout = cfg.Timeout
	}
	return NewClientWithConfig(gcfg), nil
}

// --- inputs ---

type listInput struct {
	Limit  int     `kit:"flag,inherit" help:"max results"`
	Offset int     `kit:"flag"         help:"page offset"`
	Client *Client `kit:"inject"`
}

type studyRef struct {
	Accession string  `kit:"arg"    help:"GWAS study accession ID (e.g. GCST000854)"`
	Client    *Client `kit:"inject"`
}

type countInput struct {
	Client *Client `kit:"inject"`
}

// --- handlers ---

func listStudies(ctx context.Context, in listInput, emit func(*Study) error) error {
	limit := in.Limit
	if limit <= 0 {
		limit = 10
	}
	studies, _, err := in.Client.SearchStudies(ctx, limit, in.Offset)
	if err != nil {
		return mapErr(err)
	}
	for _, s := range studies {
		if err := emit(s); err != nil {
			return err
		}
	}
	return nil
}

func getStudy(ctx context.Context, in studyRef, emit func(*Study) error) error {
	s, err := in.Client.GetStudy(ctx, in.Accession)
	if err != nil {
		return mapErr(err)
	}
	return emit(s)
}

func getCount(ctx context.Context, in countInput, emit func(*Count) error) error {
	n, err := in.Client.GetCount(ctx)
	if err != nil {
		return mapErr(err)
	}
	return emit(&Count{Label: "studies", Total: n})
}

// --- Resolver: pure string functions, no network ---

// Classify turns any accepted input into the canonical (type, id).
// Any non-empty string is treated as a GWAS study accession (e.g. GCST000854).
func (Domain) Classify(input string) (uriType, id string, err error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", "", errs.Usage("empty GWAS reference")
	}
	return "study", input, nil
}

// Locate is the inverse: the live https URL for a (type, id).
func (Domain) Locate(uriType, id string) (string, error) {
	switch uriType {
	case "study":
		return "https://www.ebi.ac.uk/gwas/study/" + id, nil
	default:
		return "", errs.Usage("gwas has no resource type %q", uriType)
	}
}

// --- helpers ---

// mapErr converts a library error into the kit error kind that carries the right
// exit code.
func mapErr(err error) error {
	return err
}
