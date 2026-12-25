// Package compare turns paired cases into a deterministic, renderer-independent report.
package compare

import (
	"cmp"
	"fmt"
	"hash/fnv"
	"maps"
	"math"
	"net/url"
	"slices"
	"strings"
	"time"

	"unnoise.dev/internal/ingest"
	"unnoise.dev/internal/pair"
	"unnoise.dev/internal/policy"
	"unnoise.dev/stats"
)

// Interval uses null for an unbounded endpoint, preserving valid JSON.
type Interval struct {
	Lo *float64 `json:"lo"`
	Hi *float64 `json:"hi"`
}

// Row keeps the confidence actually used beside the resulting verdict.
// Slice is null for overall rows, distinguishing tags with empty components.
// CohenDz is null for an infinite effect size (constant nonzero deltas).
type Row struct {
	ID             string      `json:"id"`
	Suite          string      `json:"suite"`
	Scorer         string      `json:"scorer"`
	Slice          *pair.Slice `json:"slice"`
	Family         bool        `json:"family"`
	Confidence     float64     `json:"confidence"`
	N              int         `json:"n"`
	Method         string      `json:"method"`
	Delta          float64     `json:"delta"`
	Interval       Interval    `json:"interval"`
	CohenDz        *float64    `json:"cohen_dz"`
	Verdict        string      `json:"verdict"`
	BelowMinEffect bool        `json:"below_min_effect"`
	// CasesNeeded is an integral float so large finite planning counts fit.
	CasesNeeded *float64 `json:"cases_needed,omitempty"`
	// DetectableEffect is the smallest true change this many cases reliably detect.
	DetectableEffect  *float64 `json:"detectable_effect,omitempty"`
	TooFewForInterval bool     `json:"too_few_for_interval"`
	McNemarP          *float64 `json:"mcnemar_p,omitempty"`
}

// Unpaired retains both directions; only base-only cases trigger missing-case policy.
type Unpaired struct {
	BaseOnly []pair.CaseRef `json:"base_only"`
	HeadOnly []pair.CaseRef `json:"head_only"`
}

// Reason gives renderers a stable finding and the action that determines exit status.
type Reason struct {
	Kind   string `json:"kind"`
	Action string `json:"action"`
	RowID  string `json:"row_id,omitempty"`
	Scorer string `json:"scorer,omitempty"`
}

// Decision separates policy failures from warnings without losing either finding.
type Decision struct {
	Code    int      `json:"code"`
	Reasons []Reason `json:"reasons"`
}

// Report preserves field order for the text and JSON renderers added in T16.
type Report struct {
	BaseRunID       string           `json:"base_run_id"`
	HeadRunID       string           `json:"head_run_id"`
	BaseMetadata    Metadata         `json:"base_metadata"`
	HeadMetadata    Metadata         `json:"head_metadata"`
	BaseAgeSeconds  *float64         `json:"base_age_seconds,omitempty"`
	Policy          policy.Policy    `json:"policy"`
	Seed            uint64           `json:"seed"`
	FamilySize      int              `json:"family_size"`
	FamilyMemberIDs []string         `json:"family_member_ids"`
	Rows            []Row            `json:"rows"`
	Unpaired        Unpaired         `json:"unpaired"`
	Errors          pair.ErrorCounts `json:"errors"`
	Means           Means            `json:"means"`
	Exit            Decision         `json:"exit"`
}

// AnalysisRow shares row membership and confidence between compare and plan.
type AnalysisRow struct {
	Row   Row
	Cases []pair.Case
}

// AnalysisRows applies policy selection once, before either statistical analysis.
func AnalysisRows(pairs pair.Result, p policy.Policy) ([]AnalysisRow, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	if err := checkNames(pairs, p); err != nil {
		return nil, err
	}
	var rows []AnalysisRow
	for _, g := range pairs.Groups {
		bySlice := make(map[pair.Slice][]pair.Case)
		var overall []pair.Case
		for _, c := range g.Cases {
			overall = append(overall, c)
			for _, s := range c.Slices {
				if len(p.ReportSlices) == 0 || slices.Contains(p.ReportSlices, s.Dimension) || slices.Contains(p.Gate.Slices, s.Dimension) {
					bySlice[s] = append(bySlice[s], c)
				}
			}
		}
		if len(overall) == 0 {
			continue
		}
		add := func(s *pair.Slice, cs []pair.Case) {
			family := (len(p.Gate.Scorers) == 0 || slices.Contains(p.Gate.Scorers, g.Scorer)) &&
				(s == nil || slices.Contains(p.Gate.Slices, s.Dimension))
			rows = append(rows, AnalysisRow{Row: Row{ID: rowID(g.Suite, g.Scorer, s), Suite: g.Suite, Scorer: g.Scorer, Slice: s, Family: family}, Cases: cs})
		}
		add(nil, overall)
		for s, cs := range bySlice {
			add(&s, cs)
		}
	}
	slices.SortFunc(rows, func(a, b AnalysisRow) int {
		if c := cmp.Compare(a.Row.Suite, b.Row.Suite); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Row.Scorer, b.Row.Scorer); c != 0 {
			return c
		}
		if a.Row.Slice == nil {
			if b.Row.Slice == nil {
				return 0
			}
			return -1
		}
		if b.Row.Slice == nil {
			return 1
		}
		if c := cmp.Compare(a.Row.Slice.Dimension, b.Row.Slice.Dimension); c != 0 {
			return c
		}
		return cmp.Compare(a.Row.Slice.Value, b.Row.Slice.Value)
	})
	familySize := 0
	for _, rc := range rows {
		if rc.Row.Family {
			familySize++
		}
	}
	for i := range rows {
		row := &rows[i].Row
		row.N = len(rows[i].Cases)
		row.Confidence = p.Confidence
		if row.Family && familySize > 1 {
			row.Confidence = math.Min(1-(1-p.Confidence)/float64(familySize), math.Nextafter(1, 0))
		}
	}
	return rows, nil
}

// Analyze expects Build's sorted pairing result. A nil base age omits age
// checks, keeping analysis independent of the clock and run metadata availability.
func Analyze(pairs pair.Result, p policy.Policy, baseAge *time.Duration) (Report, error) {
	rows, err := AnalysisRows(pairs, p)
	if err != nil {
		return Report{}, err
	}
	r := Report{
		BaseRunID: pairs.Base.ID, HeadRunID: pairs.Head.ID, Policy: p, Seed: p.Seed,
		FamilyMemberIDs: []string{}, Rows: []Row{},
		Unpaired: Unpaired{pairs.BaseOnly, pairs.HeadOnly}, Errors: pairs.Errors,
		Means: Means{Base: resourceMeans(pairs.Base.Records), Head: resourceMeans(pairs.Head.Records)},
	}
	r.BaseMetadata, r.HeadMetadata = metadata(pairs.Base.Records), metadata(pairs.Head.Records)
	if baseAge != nil {
		r.BaseAgeSeconds = new(max(0, baseAge.Seconds()))
	}

	for _, rc := range rows {
		if rc.Row.Family {
			r.FamilyMemberIDs = append(r.FamilyMemberIDs, rc.Row.ID)
		}
	}
	r.FamilySize = len(r.FamilyMemberIDs)
	for _, rc := range rows {
		row := rc.Row
		cs := make([]stats.PairedCase, len(rc.Cases))
		for i, c := range rc.Cases {
			cs[i] = stats.PairedCase{Base: c.Base, Head: c.Head}
		}
		result := stats.Compare(cs, stats.Config{Seed: rowSeed(p.Seed, row.ID), Confidence: row.Confidence})
		verdict := stats.Classify(result.Interval, p.MinEffect)
		if verdict.Kind == stats.NoMeaningfulChange && !rulesOut(rc.Cases, result.Delta, row.Confidence, p.MinEffect) {
			verdict.Kind = stats.Inconclusive
		}
		row.N, row.Method, row.Delta = result.N, result.Method, result.Delta
		row.Interval = Interval{finite(result.Interval.Lo), finite(result.Interval.Hi)}
		row.CohenDz = finite(result.CohenDz)
		row.Verdict, row.BelowMinEffect = verdict.Kind, verdict.BelowMinEffect
		row.TooFewForInterval = row.Interval.Lo == nil || row.Interval.Hi == nil
		if row.Verdict == stats.Inconclusive {
			row.CasesNeeded = RequiredCases(DeltaVariance(rc.Cases), FlipNoise(rc.Cases), row.Confidence, p.MinEffect)
			row.DetectableEffect = DetectableEffect(rc.Cases, row.Confidence)
		}
		row.McNemarP = mcnemar(cs)
		r.Rows = append(r.Rows, row)
	}
	r.Exit = decide(r)
	return r, nil
}

func rowID(suite, scorer string, s *pair.Slice) string {
	// Escaping components prevents tags containing '/', '=' or '%' from
	// colliding. Suite is included because case/scorer names are suite-local.
	id := url.QueryEscape(suite) + "/" + url.QueryEscape(scorer) + "/"
	if s == nil {
		return id + "overall"
	}
	return id + url.QueryEscape(s.Dimension) + "=" + url.QueryEscape(s.Value)
}

func rowSeed(seed uint64, id string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(id))
	return h.Sum64() ^ seed
}

func finite(x float64) *float64 {
	if math.IsInf(x, 0) || math.IsNaN(x) {
		return nil
	}
	return &x
}

func mcnemar(cs []stats.PairedCase) *float64 {
	b, c := 0, 0
	for _, pc := range cs {
		if len(pc.Base) != 1 || len(pc.Head) != 1 {
			return nil
		}
		x, y := pc.Base[0], pc.Head[0]
		if (x != 0 && x != 1) || (y != 0 && y != 1) {
			return nil
		}
		if x == 1 && y == 0 {
			b++
		} else if x == 0 && y == 1 {
			c++
		}
	}
	return finite(stats.McNemarExact(b, c))
}

func decide(r Report) Decision {
	d := Decision{Reasons: []Reason{}}
	add := func(reason Reason) {
		if reason.Action == "ignore" {
			return
		}
		d.Reasons = append(d.Reasons, reason)
		if reason.Action == "fail" {
			d.Code = 1
		}
	}
	for _, row := range r.Rows {
		if !row.Family {
			continue
		}
		switch row.Verdict {
		case stats.Regressed:
			kind, action := "regression", r.Policy.Gate.OnRegression
			if row.BelowMinEffect {
				kind, action = "small_regression", r.Policy.Gate.OnSmallRegression
			}
			add(Reason{Kind: kind, Action: action, RowID: row.ID})
		case stats.Inconclusive:
			add(Reason{Kind: "inconclusive", Action: r.Policy.Gate.OnInconclusive, RowID: row.ID})
		}
	}
	if len(r.Unpaired.BaseOnly) > 0 {
		add(Reason{Kind: "missing_cases", Action: r.Policy.Gate.OnMissingCases})
	}
	if r.Policy.Errors == "exclude" {
		base := make(map[string]int)
		for _, e := range r.Errors.Base {
			base[e.Scorer] = e.Count
		}
		for _, e := range r.Errors.Head {
			if e.Count > base[e.Scorer] {
				add(Reason{Kind: "errors_increased", Action: "warn", Scorer: e.Scorer})
			}
		}
	}
	if limit := r.Policy.Gate.MaxCostIncrease; limit != nil && r.Means.Base.CostUSD != nil && r.Means.Head.CostUSD != nil {
		base, head := *r.Means.Base.CostUSD, *r.Means.Head.CostUSD
		// The tolerance keeps an increase of exactly the limit (0.009 to
		// 0.0108 at 20%) from failing on float rounding.
		if head-base > base*(*limit)+1e-9*math.Abs(head) {
			add(Reason{Kind: "cost_increase", Action: "fail"})
		}
	}
	if len(r.BaseMetadata.Models) > 0 && len(r.HeadMetadata.Models) > 0 && !slices.Equal(r.BaseMetadata.Models, r.HeadMetadata.Models) {
		add(Reason{Kind: "model_changed", Action: "warn"})
	}
	maxAge, _ := policy.ParseDuration(r.Policy.Gate.MaxBaseAge) // validated before analysis
	if r.BaseAgeSeconds != nil && *r.BaseAgeSeconds > maxAge.Seconds() {
		add(Reason{Kind: "stale_base", Action: "warn"})
	}
	return d
}

// checkNames rejects requested scorers or slice dimensions that no record
// uses. Otherwise a typo such as --scorers correctnes would silently gate
// nothing and exit 0.
func checkNames(pairs pair.Result, p policy.Policy) error {
	scorers, dims := map[string]bool{}, map[string]bool{}
	for _, run := range []ingest.Run{pairs.Base, pairs.Head} {
		for _, rec := range run.Records {
			scorers[rec.Scorer] = true
			for _, tag := range rec.Tags {
				dim, _, ok := strings.Cut(tag, ":")
				if !ok {
					dim = "tag"
				}
				dims[dim] = true
			}
		}
	}
	for _, check := range []struct {
		flag  string
		want  []string
		known map[string]bool
	}{{"scorers", p.Gate.Scorers, scorers}, {"slices", p.Gate.Slices, dims}, {"report_slices", p.ReportSlices, dims}} {
		for _, name := range check.want {
			if !check.known[name] {
				known := slices.Sorted(maps.Keys(check.known))
				return fmt.Errorf("%s: %q does not appear in the input; available: %s", check.flag, name, strings.Join(known, ", "))
			}
		}
	}
	return nil
}
