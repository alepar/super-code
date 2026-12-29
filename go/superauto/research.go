package superauto

import (
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/alepar/super/shell"
	"github.com/alepar/super/wf"
)

// Shared orientation & roast-research dossier contracts, deterministic
// dossier compile/merge/rendering, and DesignRoast counter-spike hooks.
//
// Pre-design orientation and prior-art discovery is governed by --param orient
// (off|quick|standard|deep; see orient.go). Roast-time premise verification
// and counter-spikes are governed by --param design-research (on/roast | off).

const (
	DesignResearchParam = "design-research"
	ResearchCapParam    = "research-cap"
	SpikeCapParam       = "spike-cap"

	DefaultResearchCap = 5
	DefaultSpikeCap    = 2
	maxResearchCap     = 12
	maxSpikeCap        = 6

	ResearchDossierJSONPath = "research/dossier.json"
	ResearchDossierMDPath   = "research/dossier.md"
	researchDossierFile     = "research-dossier.md"
)

type ResearchMode string

const (
	ResearchModeOff   ResearchMode = "off"
	ResearchModeRoast ResearchMode = "roast"
)

// ParseResearchMode reads a design-research value; "", "on", and "roast"
// enable roast-time premise verification; "off" disables it. Legacy "triage"
// and "hybrid" values are retired in favor of --param orient=standard|deep.
func ParseResearchMode(s string) (ResearchMode, error) {
	v := strings.TrimSpace(s)
	switch v {
	case "", "on", string(ResearchModeRoast):
		return ResearchModeRoast, nil
	case string(ResearchModeOff):
		return ResearchModeOff, nil
	case "triage", "hybrid":
		return "", fmt.Errorf("%s %q is retired; use --param orient=standard|deep for pre-design orientation and design-research=on|off for roast verification", DesignResearchParam, s)
	default:
		return "", fmt.Errorf("%s %q: want on, roast, or off (use --param orient=standard|deep for pre-design orientation)", DesignResearchParam, s)
	}
}

// roastResearchMode is the research mode passed to DesignRoast ("" when off).
func (m ResearchMode) roastResearchMode() string {
	if m == ResearchModeOff {
		return ""
	}
	return string(m)
}

func parseCap(name, s string, def, max int) (int, error) {
	v := strings.TrimSpace(s)
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 || n > max {
		return 0, fmt.Errorf("%s %q: want an integer from 0 to %d", name, s, max)
	}
	return n, nil
}

var (
	designResearchParamSpec = wf.ParamSpec{
		Name:   DesignResearchParam,
		Value:  string(ResearchModeRoast),
		Source: "design-roast premise verification and counter-spikes: on/roast (default) or off (pre-design discovery is --param orient)",
	}
	researchCapParamSpec = wf.ParamSpec{
		Name:   ResearchCapParam,
		Value:  strconv.Itoa(DefaultResearchCap),
		Source: "max orientation discovery items per wave (default by orient depth: standard=5, deep=6)",
		Derive: func(wf.RunContext) (string, error) { return "", nil },
	}
	spikeCapParamSpec = wf.ParamSpec{
		Name:   SpikeCapParam,
		Value:  strconv.Itoa(DefaultSpikeCap),
		Source: "max runnable spikes in orient and counter-spikes in design-roast (default: roast=2; orient standard=2, deep=4; 0 disables spikes)",
		Derive: func(wf.RunContext) (string, error) { return "", nil },
	}
)

func researchParamSpecs() []wf.ParamSpec {
	return []wf.ParamSpec{designResearchParamSpec, researchCapParamSpec, spikeCapParamSpec}
}

func researchPreflight() wf.PreflightCheck {
	return wf.PreflightCheck{Name: DesignResearchParam, Run: func(c wf.PreflightContext) *wf.Refusal {
		raw := c.Params[DesignResearchParam]
		if _, err := ParseResearchMode(raw); err != nil {
			v := strings.TrimSpace(raw)
			if v == "triage" || v == "hybrid" {
				return &wf.Refusal{Cause: err.Error(), Remedy: "pass --param orient=standard|deep for pre-design discovery and design-research=on|off for roast verification"}
			}
			return &wf.Refusal{Cause: err.Error(), Remedy: "pass design-research=on|off (or roast); use --param orient=standard|deep for pre-design discovery"}
		}
		if _, err := parseCap(ResearchCapParam, c.Params[ResearchCapParam], DefaultResearchCap, maxResearchCap); err != nil {
			return &wf.Refusal{Cause: err.Error(), Remedy: fmt.Sprintf("pass research-cap=0..%d", maxResearchCap)}
		}
		if _, err := parseCap(SpikeCapParam, c.Params[SpikeCapParam], DefaultSpikeCap, maxSpikeCap); err != nil {
			return &wf.Refusal{Cause: err.Error(), Remedy: fmt.Sprintf("pass spike-cap=0..%d", maxSpikeCap)}
		}
		return nil
	}}
}

// applyResearch fills the research fields of preflightInfo, applies explicit
// research-cap and spike-cap overrides to Orient when enabled, and ensures
// ResearchDossierPath is set whenever pf.OrientEnabled || pf.ResearchMode != "".
func applyResearch(pf *preflightInfo, modeRaw, capRaw, spikeRaw, slug string) {
	if pf.OrientEnabled {
		if strings.TrimSpace(capRaw) != "" {
			if rc, err := parseCap(ResearchCapParam, capRaw, pf.OrientItemCap, maxResearchCap); err == nil {
				pf.OrientItemCap = rc
			}
		}
		if strings.TrimSpace(spikeRaw) != "" {
			if sc, err := parseCap(SpikeCapParam, spikeRaw, pf.OrientSpikeCap, maxSpikeCap); err == nil {
				pf.OrientSpikeCap = sc
			}
		}
	}
	mode, err := ParseResearchMode(modeRaw)
	if err == nil && mode != ResearchModeOff {
		rc, rErr := parseCap(ResearchCapParam, capRaw, DefaultResearchCap, maxResearchCap)
		if rErr != nil {
			rc = DefaultResearchCap
		}
		sc, sErr := parseCap(SpikeCapParam, spikeRaw, DefaultSpikeCap, maxSpikeCap)
		if sErr != nil {
			sc = DefaultSpikeCap
		}
		pf.ResearchMode = string(mode)
		pf.ResearchCap = rc
		pf.SpikeCap = sc
	}
	if pf.OrientEnabled || pf.ResearchMode != "" {
		pf.ResearchDossierPath = path.Join(pf.WorktreePath, researchDossierRel(slug))
	}
}

func researchDossierRel(slug string) string {
	return path.Join("docs/super-code/specs", slug, researchDossierFile)
}

// ---- Typed research & orientation dossier contracts ----

type ResearchKind string

const (
	ResearchSourceDiscovery ResearchKind = "source-discovery"
	ResearchAlternatives    ResearchKind = "alternatives"
	ResearchDocsVerify      ResearchKind = "docs-verify"
	ResearchSpike           ResearchKind = "spike"
)

type ResearchTrigger string

const (
	TriggerReusableAsset    ResearchTrigger = "reusable-asset"
	TriggerPriorDesign      ResearchTrigger = "prior-design"
	TriggerExternalChoice   ResearchTrigger = "external-choice"
	TriggerExternalContract ResearchTrigger = "external-contract"
	TriggerRuntimeSpike     ResearchTrigger = "runtime-spike"
	TriggerDomainPriorArt   ResearchTrigger = "domain-prior-art"
)

type ResearchStatus string

const (
	ResearchVerified     ResearchStatus = "verified"
	ResearchRefuted      ResearchStatus = "refuted"
	ResearchInconclusive ResearchStatus = "inconclusive"
)

var (
	researchKinds = []ResearchKind{
		ResearchSourceDiscovery,
		ResearchAlternatives,
		ResearchDocsVerify,
		ResearchSpike,
	}
	researchTriggers = []ResearchTrigger{
		TriggerReusableAsset,
		TriggerPriorDesign,
		TriggerExternalChoice,
		TriggerExternalContract,
		TriggerRuntimeSpike,
		TriggerDomainPriorArt,
	}
	researchStatuses  = []ResearchStatus{ResearchVerified, ResearchRefuted, ResearchInconclusive}
	orientStopReasons = []string{"scope-settled", "saturated", "wave-cap", "degraded"}
	researchIDRE      = regexp.MustCompile(`^R[1-9][0-9]*$`)
)

type SourceSurveyEntry struct {
	Source string `json:"source" maxlen:"200" description:"MCP server/tool namespace, CLI, doc index, or web source inspected."`
	Used   bool   `json:"used" description:"True if queried during orientation."`
	Reason string `json:"reason" maxlen:"400" description:"Why this source was queried or skipped for this goal."`
}

type OrientationSummary struct {
	Summary           string              `json:"summary" maxlen:"2500" description:"Decision-oriented synthesis of what matters most before designing."`
	SourcesSurveyed   []SourceSurveyEntry `json:"sourcesSurveyed" description:"Available discovery sources evaluated and whether each was used."`
	ReusableParts     []string            `json:"reusableParts,omitempty" maxlen:"800" description:"Existing services, internal/external libraries, or components to reuse/extend (citing [R#] or source)."`
	PriorDesigns      []string            `json:"priorDesigns,omitempty" maxlen:"800" description:"Prior specs, ADRs, RFCs, or org decisions to account for (citing [R#] or source)."`
	DesignCorrections []string            `json:"designCorrections,omitempty" maxlen:"800" description:"Prior-art insights, pitfalls, or tradeoffs that should shape or correct the design."`
	OpenGaps          []string            `json:"openGaps,omitempty" maxlen:"800" description:"Unresolved unknowns, inaccessible sources, or zero-hit searches downstream stages need not repeat."`
	WavesCompleted    int                 `json:"wavesCompleted" description:"Number of parallel discovery waves completed (0 if settled in OrientScope)."`
	StopReason        string              `json:"stopReason" maxlen:"64" description:"scope-settled, saturated, wave-cap, or degraded."`
}

type ResearchItem struct {
	ID            string          `json:"id" pattern:"^R[1-9][0-9]*$" description:"R1, R2, ... unique within the wave."`
	Kind          ResearchKind    `json:"kind" maxlen:"32" description:"source-discovery, alternatives, docs-verify or spike."`
	Trigger       ResearchTrigger `json:"trigger" maxlen:"32" description:"reusable-asset, prior-design, external-choice, external-contract, runtime-spike or domain-prior-art."`
	Question      string          `json:"question" maxlen:"600" description:"The one question this item answers."`
	Hypothesis    string          `json:"hypothesis,omitempty" maxlen:"600" description:"What you expect the answer to be, if anything."`
	CheapestCheck string          `json:"cheapestCheck" maxlen:"800" description:"The cheapest check that answers it: a primary doc, MCP/CLI query, or minimal spike plan."`
	KillCriteria  string          `json:"killCriteria" maxlen:"600" description:"The observation that refutes the hypothesis or forces a different design."`
	ScopePaths    []string        `json:"scopePaths,omitempty" maxlen:"400" description:"Optional repository files that give the worker context."`
}

type ResearchCitation struct {
	Source string `json:"source" maxlen:"600" description:"URL, MCP tool/doc ID, repository file:line, or the command that was run."`
	Quote  string `json:"quote" maxlen:"1200" description:"Verbatim excerpt or observed output line."`
}

type ResearchFinding struct {
	ID                 string             `json:"id" pattern:"^R[1-9][0-9]*$" description:"The research item ID this finding answers."`
	Kind               ResearchKind       `json:"kind" maxlen:"32" description:"source-discovery, alternatives, docs-verify or spike."`
	Status             ResearchStatus     `json:"status" maxlen:"32" description:"verified, refuted or inconclusive."`
	Question           string             `json:"question,omitempty" maxlen:"600" description:"The question answered (copied from the item)."`
	Conclusion         string             `json:"conclusion" maxlen:"1500" description:"What was established."`
	DesignImplications []string           `json:"designImplications" maxlen:"800" description:"Concrete constraints for the spec and task DAG; required unless inconclusive."`
	Alternatives       []string           `json:"alternatives,omitempty" maxlen:"600" description:"Options compared (kind alternatives)."`
	Citations          []ResearchCitation `json:"citations" description:"Evidence; at least one for verified or refuted."`
	SpikeCommand       string             `json:"spikeCommand,omitempty" maxlen:"1000" description:"The exact probe command (kind spike)."`
	SpikeArtifact      string             `json:"spikeArtifact,omitempty" maxlen:"1000" description:"Path of the captured spike log."`
	Limitations        string             `json:"limitations,omitempty" maxlen:"800" description:"What the evidence does not cover."`
	Source             string             `json:"source,omitempty" maxlen:"32" description:"Stage that produced the finding: orient or roast (set by the workflow)."`
}

type ResearchDossier struct {
	Version     int                 `json:"version"`
	SourceStage string              `json:"sourceStage"`
	Orientation *OrientationSummary `json:"orientation,omitempty"`
	Items       []ResearchFinding   `json:"items"`
	SkippedWhy  string              `json:"skippedWhy,omitempty"`
}

func checkSourceSurveyEntries(entries []SourceSurveyEntry) error {
	for i, e := range entries {
		if strings.TrimSpace(e.Source) == "" {
			return fmt.Errorf("sourcesSurveyed[%d]: source is required", i)
		}
		if strings.TrimSpace(e.Reason) == "" {
			return fmt.Errorf("sourcesSurveyed[%d] (%s): reason is required", i, e.Source)
		}
	}
	return nil
}

func checkOrientationSummary(s OrientationSummary) error {
	if strings.TrimSpace(s.Summary) == "" {
		return fmt.Errorf("summary is required")
	}
	if !containsStopReason(s.StopReason) {
		return fmt.Errorf("stopReason %q: want scope-settled, saturated, wave-cap, or degraded", s.StopReason)
	}
	return checkSourceSurveyEntries(s.SourcesSurveyed)
}

func checkResearchItems(items []ResearchItem, itemCap, spikeCap int) error {
	if items == nil {
		return fmt.Errorf("items is required (use [] when no research is needed)")
	}
	if len(items) > itemCap {
		return fmt.Errorf("items has %d entries, the cap is %d: keep only the load-bearing ones", len(items), itemCap)
	}
	spikes := 0
	seen := map[string]bool{}
	for i, it := range items {
		switch {
		case !researchIDRE.MatchString(it.ID):
			return fmt.Errorf("item %d: id %q must look like R1", i, it.ID)
		case seen[it.ID]:
			return fmt.Errorf("item %d: duplicate id %q", i, it.ID)
		case !containsKind(it.Kind):
			return fmt.Errorf("item %s: kind must be source-discovery, alternatives, docs-verify or spike", it.ID)
		case !containsTrigger(it.Trigger):
			return fmt.Errorf("item %s: trigger must be reusable-asset, prior-design, external-choice, external-contract, runtime-spike or domain-prior-art", it.ID)
		case strings.TrimSpace(it.Question) == "":
			return fmt.Errorf("item %s: question is required", it.ID)
		case strings.TrimSpace(it.CheapestCheck) == "":
			return fmt.Errorf("item %s: cheapestCheck is required", it.ID)
		case strings.TrimSpace(it.KillCriteria) == "":
			return fmt.Errorf("item %s: killCriteria is required", it.ID)
		}
		seen[it.ID] = true
		if it.Kind == ResearchSpike {
			spikes++
		}
	}
	if spikes > spikeCap {
		return fmt.Errorf("items request %d spikes, the cap is %d: keep only the load-bearing spikes", spikes, spikeCap)
	}
	return nil
}

// checkResearchFinding validates a worker or seat finding. spikeLogPresent is
// the observed state of the spike log (ignored unless kind is spike).
func checkResearchFinding(f ResearchFinding, spikeLogPresent bool) error {
	switch {
	case !researchIDRE.MatchString(f.ID):
		return fmt.Errorf("id %q must look like R1", f.ID)
	case !containsKind(f.Kind):
		return fmt.Errorf("kind must be source-discovery, alternatives, docs-verify or spike")
	case !containsStatus(f.Status):
		return fmt.Errorf("status must be verified, refuted or inconclusive")
	case strings.TrimSpace(f.Conclusion) == "":
		return fmt.Errorf("conclusion is required")
	}
	if f.Status == ResearchInconclusive {
		return nil
	}
	if len(f.DesignImplications) == 0 {
		return fmt.Errorf("designImplications is required unless status is inconclusive")
	}
	if len(f.Citations) == 0 {
		return fmt.Errorf("a %s finding needs at least one citation", f.Status)
	}
	for i, c := range f.Citations {
		if strings.TrimSpace(c.Source) == "" || strings.TrimSpace(c.Quote) == "" {
			return fmt.Errorf("citation %d needs both source and quote", i)
		}
	}
	if f.Kind == ResearchSpike {
		if strings.TrimSpace(f.SpikeCommand) == "" {
			return fmt.Errorf("a %s spike needs spikeCommand", f.Status)
		}
		if !spikeLogPresent {
			return fmt.Errorf("a %s spike needs its captured output written to SPIKE_LOG_PATH", f.Status)
		}
	}
	return nil
}

func containsKind(k ResearchKind) bool {
	return slices.Contains(researchKinds, k)
}

func containsTrigger(t ResearchTrigger) bool {
	return slices.Contains(researchTriggers, t)
}

func containsStatus(s ResearchStatus) bool {
	return slices.Contains(researchStatuses, s)
}

func containsStopReason(s string) bool {
	return slices.Contains(orientStopReasons, strings.TrimSpace(s))
}

func exampleResearchItem() ResearchItem {
	return ResearchItem{ID: "R1", Kind: ResearchDocsVerify, Trigger: TriggerExternalContract,
		Question: "Does the CLI accept --foo?", CheapestCheck: "Read the CLI reference for --foo.", KillCriteria: "The reference does not list --foo."}
}

func exampleResearchFinding() ResearchFinding {
	return ResearchFinding{ID: "R1", Kind: ResearchDocsVerify, Status: ResearchVerified,
		Conclusion: "The CLI accepts --foo.", DesignImplications: []string{"Pass --foo when launching."},
		Citations: []ResearchCitation{{Source: "https://example.com/cli#foo", Quote: "--foo enables foo"}}}
}

// ---- Dossier compile, merge and rendering (pure) ----

type researchDossierOut struct {
	Dossier     ResearchDossier `json:"dossier"`
	DossierJSON string          `json:"dossierJson"`
	DossierMD   string          `json:"dossierMd"`
	Count       int             `json:"count"`
	Spikes      int             `json:"spikes"`
	HasContent  bool            `json:"hasContent,omitempty"`
	// Added counts items this stage added (DossierMerge: roast findings).
	Added int `json:"added"`
	// HasRefuted is true when DossierMerge added at least one refuted roast finding.
	HasRefuted bool `json:"hasRefuted,omitempty"`
	// RefutedSummary is a markdown block of newly refuted roast findings for DesignRefine.
	RefutedSummary string `json:"refutedSummary,omitempty"`
	// Route carries the DesignRoast exit for DossierMerge ("exit" or "gate").
	Route string `json:"route,omitempty"`
}

func summarizeRefutedResearch(items []ResearchFinding) (bool, string) {
	var b strings.Builder
	n := 0
	for _, f := range items {
		if f.Status != ResearchRefuted {
			continue
		}
		if n == 0 {
			b.WriteString("## Refuted research assumptions (must be resolved in spec.md and design-plan.json)\n")
		}
		n++
		fmt.Fprintf(&b, "\n- **[%s] (%s, refuted)**: %s\n", f.ID, f.Kind, oneLine(f.Question))
		fmt.Fprintf(&b, "  - Conclusion: %s\n", oneLine(f.Conclusion))
		for _, imp := range f.DesignImplications {
			fmt.Fprintf(&b, "  - Implication: %s\n", oneLine(imp))
		}
	}
	return n > 0, b.String()
}

func researchIDNum(id string) int {
	n, _ := strconv.Atoi(strings.TrimPrefix(id, "R"))
	return n
}

func sortFindings(fs []ResearchFinding) {
	sort.SliceStable(fs, func(i, j int) bool { return researchIDNum(fs[i].ID) < researchIDNum(fs[j].ID) })
}

func cloneOrientationSummary(o *OrientationSummary) *OrientationSummary {
	if o == nil {
		return nil
	}
	cp := *o
	cp.SourcesSurveyed = slices.Clone(o.SourcesSurveyed)
	cp.ReusableParts = slices.Clone(o.ReusableParts)
	cp.PriorDesigns = slices.Clone(o.PriorDesigns)
	cp.DesignCorrections = slices.Clone(o.DesignCorrections)
	cp.OpenGaps = slices.Clone(o.OpenGaps)
	return &cp
}

// collectWaveFindings decodes settled worker nodes for items; any node that
// settled without a usable finding becomes an inconclusive item carrying the
// failure so a dead worker never aborts orientation or design.
func collectWaveFindings(items []ResearchItem, res wf.GraphResult, source string) []ResearchFinding {
	byID := map[string]ResearchFinding{}
	collect := func(n wf.SettledNode, failed bool) {
		f, err := wf.DecodeNodeResult[ResearchFinding](n)
		if err != nil || f.ID == "" {
			f = ResearchFinding{ID: n.ID, Status: ResearchInconclusive, Conclusion: "research worker produced no finding"}
			if err != nil {
				f.Limitations = truncateTail("decode: "+err.Error(), 700)
			} else if failed {
				f.Limitations = fmt.Sprintf("worker ended %v", n.Class)
			}
		}
		f.ID = n.ID
		byID[n.ID] = f
	}
	for _, n := range res.Completed {
		collect(n, false)
	}
	for _, n := range res.Failed {
		collect(n, true)
	}
	out := make([]ResearchFinding, 0, len(items))
	for _, it := range items {
		f, ok := byID[it.ID]
		if !ok {
			f = ResearchFinding{ID: it.ID, Status: ResearchInconclusive, Conclusion: "research item did not run", Limitations: "dropped before it settled"}
		}
		if f.Kind == "" {
			f.Kind = it.Kind
		}
		if f.Question == "" {
			f.Question = it.Question
		}
		if f.Source == "" {
			f.Source = source
		}
		out = append(out, f)
	}
	sortFindings(out)
	return out
}

func compileDossier(items []ResearchItem, res wf.GraphResult) ResearchDossier {
	return ResearchDossier{
		Version:     1,
		SourceStage: "orient",
		Items:       collectWaveFindings(items, res, "orient"),
	}
}

// mergeDossier preserves pre.Orientation verbatim, keeps pre.Items, and appends
// roast findings renumbered after pre's IDs so every item ID stays unique.
func mergeDossier(pre ResearchDossier, roast []ResearchFinding) ResearchDossier {
	orientCopy := cloneOrientationSummary(pre.Orientation)
	version := 1
	if orientCopy != nil {
		version = 2
	}
	out := ResearchDossier{
		Version:     version,
		Orientation: orientCopy,
		Items:       append([]ResearchFinding(nil), pre.Items...),
	}
	next := 0
	for _, f := range out.Items {
		next = max(next, researchIDNum(f.ID))
	}
	for _, f := range roast {
		next++
		f.ID = "R" + strconv.Itoa(next)
		f.Source = "roast"
		out.Items = append(out.Items, f)
	}
	hasPre := orientCopy != nil || len(pre.Items) > 0
	switch {
	case hasPre && len(roast) > 0:
		out.SourceStage = "merged"
	case len(roast) > 0:
		out.SourceStage = "roast"
	default:
		out.SourceStage = "orient"
	}
	return out
}

func countSpikes(fs []ResearchFinding) int {
	n := 0
	for _, f := range fs {
		if f.Kind == ResearchSpike && strings.TrimSpace(f.SpikeCommand) != "" {
			n++
		}
	}
	return n
}

func countRoastSpikes(fs []ResearchFinding) int {
	n := 0
	for _, f := range fs {
		if f.Source == "roast" && f.Kind == ResearchSpike && strings.TrimSpace(f.SpikeCommand) != "" {
			n++
		}
	}
	return n
}

func dossierOut(d ResearchDossier, added int) researchDossierOut {
	raw, _ := json.MarshalIndent(d, "", "  ")
	return researchDossierOut{
		Dossier:     d,
		DossierJSON: string(raw) + "\n",
		DossierMD:   renderDossierMD(d),
		Count:       len(d.Items),
		Spikes:      countSpikes(d.Items),
		HasContent:  len(d.Items) > 0 || d.Orientation != nil,
		Added:       added,
	}
}

// renderDossierMD is the deterministic human and agent view of a dossier.
// Orientation Summary is rendered first so even truncated downstream prebundles
// preserve the high-level orientation synthesis intact.
func renderDossierMD(d ResearchDossier) string {
	var b strings.Builder
	b.WriteString("# Orientation & Research Dossier\n\n")
	fmt.Fprintf(&b, "Source stage: %s. Items: %d. Cite items as [R1], [R2], ...\n", d.SourceStage, len(d.Items))
	if d.SkippedWhy != "" {
		fmt.Fprintf(&b, "\nSkipped: %s\n", oneLine(d.SkippedWhy))
	}
	if o := d.Orientation; o != nil {
		b.WriteString("\n## Orientation Summary\n\n")
		fmt.Fprintf(&b, "Waves completed: %d. Stop reason: %s.\n", o.WavesCompleted, oneLine(o.StopReason))
		if s := strings.TrimSpace(o.Summary); s != "" {
			fmt.Fprintf(&b, "\n%s\n", s)
		}
		if len(o.ReusableParts) > 0 {
			b.WriteString("\n### Reusable Services, Libraries & Prior Art\n")
			for _, s := range o.ReusableParts {
				fmt.Fprintf(&b, "- %s\n", oneLine(s))
			}
		}
		if len(o.PriorDesigns) > 0 {
			b.WriteString("\n### Prior Designs & Institutional Context\n")
			for _, s := range o.PriorDesigns {
				fmt.Fprintf(&b, "- %s\n", oneLine(s))
			}
		}
		if len(o.DesignCorrections) > 0 {
			b.WriteString("\n### Design Guidance & Pitfalls\n")
			for _, s := range o.DesignCorrections {
				fmt.Fprintf(&b, "- %s\n", oneLine(s))
			}
		}
		if len(o.SourcesSurveyed) > 0 {
			b.WriteString("\n### Sources Surveyed\n")
			for _, src := range o.SourcesSurveyed {
				used := "skipped"
				if src.Used {
					used = "used"
				}
				fmt.Fprintf(&b, "- **%s** (%s): %s\n", oneLine(src.Source), used, oneLine(src.Reason))
			}
		}
		if len(o.OpenGaps) > 0 {
			b.WriteString("\n### Open Gaps & Zero-Hit Searches\n")
			for _, s := range o.OpenGaps {
				fmt.Fprintf(&b, "- %s\n", oneLine(s))
			}
		}
	}
	if len(d.Items) > 0 {
		b.WriteString("\n## Research Findings Ledger\n")
		for _, f := range d.Items {
			fmt.Fprintf(&b, "\n## [%s] %s — %s", f.ID, f.Kind, f.Status)
			if f.Source != "" {
				fmt.Fprintf(&b, " (%s)", f.Source)
			}
			b.WriteString("\n\n")
			if q := strings.TrimSpace(f.Question); q != "" {
				fmt.Fprintf(&b, "Question: %s\n\n", oneLine(q))
			}
			fmt.Fprintf(&b, "Conclusion: %s\n", strings.TrimSpace(f.Conclusion))
			if len(f.DesignImplications) > 0 {
				b.WriteString("\nDesign implications:\n")
				for _, s := range f.DesignImplications {
					fmt.Fprintf(&b, "- %s\n", oneLine(s))
				}
			}
			if len(f.Alternatives) > 0 {
				b.WriteString("\nAlternatives compared:\n")
				for _, s := range f.Alternatives {
					fmt.Fprintf(&b, "- %s\n", oneLine(s))
				}
			}
			if len(f.Citations) > 0 {
				b.WriteString("\nEvidence:\n")
				for _, c := range f.Citations {
					fmt.Fprintf(&b, "- %s: \"%s\"\n", oneLine(c.Source), oneLine(c.Quote))
				}
			}
			if f.SpikeCommand != "" {
				fmt.Fprintf(&b, "\nSpike command: `%s`\n", oneLine(f.SpikeCommand))
			}
			if f.SpikeArtifact != "" {
				fmt.Fprintf(&b, "Spike log: %s\n", oneLine(f.SpikeArtifact))
			}
			if l := strings.TrimSpace(f.Limitations); l != "" {
				fmt.Fprintf(&b, "\nLimitations: %s\n", oneLine(l))
			}
		}
	}
	return b.String()
}

// renderDossierIndex is the compact dossier view the roast scouts and seats
// get: settled orientation assets/decisions and [R#] items they should not
// re-research without a specific flaw.
func renderDossierIndex(d *ResearchDossier) string {
	if d == nil {
		return ""
	}
	var b strings.Builder
	if o := d.Orientation; o != nil {
		for _, rp := range o.ReusableParts {
			if s := oneLine(truncateTail(rp, 300)); s != "" {
				fmt.Fprintf(&b, "- [Reusable] %s\n", s)
			}
		}
		for _, pd := range o.PriorDesigns {
			if s := oneLine(truncateTail(pd, 300)); s != "" {
				fmt.Fprintf(&b, "- [Prior design] %s\n", s)
			}
		}
	}
	for _, f := range d.Items {
		fmt.Fprintf(&b, "- [%s] %s, %s: %s\n", f.ID, f.Kind, f.Status, oneLine(truncateTail(f.Conclusion, 300)))
	}
	return b.String()
}

const spikeWorktreeAddScript = `set -euo pipefail
wt="$1"
base="$2"
if git worktree list --porcelain | grep -qx "worktree $(pwd)/$wt"; then
  exit 0
fi
rm -rf -- "$wt"
mkdir -p "$(dirname "$wt")"
git worktree add --detach -- "$wt" "$base"
python3 -c '` + linkWorktreeNodeModulesPy + `' "$wt"`

// spikeWorktreeRemoveScript always exits 0: cleanup is best effort and must
// never strand the run; run-arm hygiene checks verify the result.
const spikeWorktreeRemoveScript = `wt="$1"
if [ -e "$wt" ] || git worktree list --porcelain | grep -qx "worktree $(pwd)/$wt"; then
  git worktree remove --force -- "$wt" >/dev/null 2>&1 || rm -rf -- "$wt"
fi
git worktree prune >/dev/null 2>&1 || true
exit 0`

// ---- Dossier effects ----

func writeDossierRecordsEffects(stage string) []wf.Effect {
	return []wf.Effect{
		shell.Effect(
			wf.KeyWith("research-dossier-json-"+stage, wf.Template("{slug}"), wf.Template("{run}"), wf.Template("{count}")),
			shell.RunWith("bash", "-c", atomicWriteRecordScript, "research-dossier-json", effectRecordPath(ResearchDossierJSONPath)).WithStdinTemplate(wf.Template("{dossierJson}")),
		),
		shell.Effect(
			wf.KeyWith("research-dossier-md-"+stage, wf.Template("{slug}"), wf.Template("{run}"), wf.Template("{count}")),
			shell.RunWith("bash", "-c", atomicWriteRecordScript, "research-dossier-md", effectRecordPath(ResearchDossierMDPath)).WithStdinTemplate(wf.Template("{dossierMd}")),
		),
	}
}

const commitDossierScript = `set -euo pipefail
restore() {
  git -C "$1" reset -q HEAD -- "$2" 2>/dev/null || true
  if git -C "$1" cat-file -e "HEAD:$2" 2>/dev/null; then
    git -C "$1" checkout -q HEAD -- "$2" 2>/dev/null || true
  else
    rm -f -- "$1/$2" || true
  fi
}
if ! git -C "$1" add -f -- "$2"; then
  restore "$1" "$2"
  exit 1
fi
if ! git -C "$1" diff --cached --quiet -- "$2"; then
  if ! git -C "$1" commit -m "docs: research dossier" -- "$2"; then
    restore "$1" "$2"
    exit 1
  fi
fi`

// commitDossierEffects writes the rendered dossier next to the spec in the
// integration worktree and commits it (with -f so repos that .gitignore
// docs/super-code still record it on the run branch), so standalone
// super-code runs and task workers can reuse it.
func commitDossierEffects(stage string) []wf.Effect {
	return []wf.Effect{
		shell.Effect(
			wf.KeyWith("research-dossier-spec-"+stage, wf.Template("{slug}"), wf.Template("{run}"), wf.Template("{count}")),
			shell.RunWith("bash", "-c", atomicWriteRecordScript, "research-dossier-spec", wf.PathText("{integrationWorktree}/docs/super-code/specs/{slug}/"+researchDossierFile)).WithStdinTemplate(wf.Template("{dossierMd}")),
		),
		shell.Effect(
			wf.KeyWith("research-dossier-commit-"+stage, wf.Template("{slug}"), wf.Template("{run}"), wf.Template("{count}")),
			shell.RunWith(
				"bash", "-c", commitDossierScript, "research-dossier-commit",
				wf.PathText("{integrationWorktree}"),
				wf.Template("docs/super-code/specs/{slug}/"+researchDossierFile),
			),
		),
	}
}

func dossierEffects(stage string) []wf.Effect {
	return append(writeDossierRecordsEffects(stage), commitDossierEffects(stage)...)
}

// roastSpikeBudget is the counter-spike budget left for DesignRoast.
func roastSpikeBudget(pf preflightInfo, usedRoastSpikes int) int {
	if ResearchMode(pf.ResearchMode) == ResearchModeRoast {
		return max(pf.SpikeCap-usedRoastSpikes, 0)
	}
	return 0
}

// ---- Roast research hooks ----

// spikeAllowance marks the top-ranked judged findings that carry a structured
// spike, up to the counter-spike budget. judged is already ranked.
func spikeAllowance(judged []RoastFinding, budget int) map[string]bool {
	out := map[string]bool{}
	for _, f := range judged {
		if len(out) >= budget {
			break
		}
		if strings.TrimSpace(f.Spike) != "" {
			out[f.ID] = true
		}
	}
	return out
}

// spikeSeat is the seat that may run a counter-spike: the single judge when
// the panel has one seat, otherwise the reproduce seat.
func spikeSeat(plan RoastPlan) string {
	if plan.SingleJudge {
		return singleJudgeSeat(plan.Mode)
	}
	return "reproduce"
}

// checkSeatResearch validates a judge seat's research finding. The seat's
// captured command and output live in its vote.md artifact, which the engine
// requires, so a spike here needs its command but no separate log.
func checkSeatResearch(f ResearchFinding, seat RoastSeat) error {
	if seat.Name != "" && seat.ResearchMode == "" {
		return fmt.Errorf("research is only accepted in a design research run; omit it")
	}
	if f.Kind == ResearchSpike && seat.Name != "" && !seat.SpikeAllowed {
		return fmt.Errorf("this seat has no counter-spike budget: report the premise as docs-verify or inconclusive instead of spike")
	}
	return checkResearchFinding(f, true)
}

// collectSeatResearch gathers the research findings judge seats recorded,
// in finding order, with spike artifacts pointing at the seat's vote.md.
func collectSeatResearch(verdicts []RoastPanelVerdict, items map[string]RoastFinding) []ResearchFinding {
	var out []ResearchFinding
	for _, v := range verdicts {
		for _, vote := range v.Votes {
			if vote.Research == nil {
				continue
			}
			f := *vote.Research
			if f.Kind == ResearchSpike && f.SpikeArtifact == "" {
				f.SpikeArtifact = vote.Doc.Path
			}
			if f.Question == "" {
				f.Question = "Roast finding " + v.Finding + " (" + vote.Seat + " seat)"
				if item, ok := items[v.Finding]; ok && item.Claim != "" {
					f.Question = item.Claim
				}
			}
			out = append(out, f)
		}
	}
	return out
}

// ---- DesignRoastResearch & DossierMerge wiring ----

type (
	DesignRoastResearch struct{}
	DossierMerge        struct{}
)

// researchRoastInput adds the research fields to a design roast input.
func researchRoastInput(in RoastInput, pf preflightInfo, pre researchDossierOut) RoastInput {
	mode := ResearchMode(pf.ResearchMode)
	in.ResearchMode = mode.roastResearchMode()
	if pre.HasContent || len(pre.Dossier.Items) > 0 || pre.Dossier.Orientation != nil {
		dossier := pre.Dossier
		in.ResearchDossier = &dossier
	}
	in.ResearchDossierPath = pf.ResearchDossierPath
	in.SpikeCap = roastSpikeBudget(pf, countRoastSpikes(pre.Dossier.Items))
	return in
}

// addResearchRoast declares DesignRoastResearch -> DossierMerge -> (exit | gate),
// reading OrientCompile's pre-design dossier on round 1 (or zero dossier when
// orient=off|quick) and preserving OrientationSummary across roast merges.
func addResearchRoast[PF any](
	d *wf.Def,
	roastChild wf.Child[RoastInput, RoastResult],
	preflight *wf.Compute[PF, preflightInfo],
	orientCompile *wf.Compute[OrientCompile, researchDossierOut],
	designRoastRound wf.Counter,
	base func(wf.Ctx) RoastInput,
	exit, gate wf.State,
) (*wf.Sub[DesignRoastResearch, RoastInput, RoastResult], *wf.Compute[DossierMerge, researchDossierOut]) {
	var merge *wf.Compute[DossierMerge, researchDossierOut]
	priorDossier := func(c wf.Ctx) researchDossierOut {
		if c.Count(designRoastRound) > 0 {
			if prev := wf.ComputedOf(c, merge); prev.Dossier.Version > 0 || prev.HasContent {
				return prev
			}
		}
		if orientCompile != nil {
			return wf.ComputedOf(c, orientCompile)
		}
		return researchDossierOut{}
	}
	roast := wf.NewSub[DesignRoastResearch](d, roastChild, func(c wf.Ctx) RoastInput {
		return researchRoastInput(base(c), wf.ComputedOf(c, preflight), priorDossier(c))
	}).Labels("roast", "roast-design")
	merge = wf.NewCompute[DossierMerge](d, func(c wf.Ctx) (researchDossierOut, error) {
		r := wf.ChildResult(c, roast)
		out := dossierOut(mergeDossier(priorDossier(c).Dossier, r.Research), len(r.Research))
		if len(r.Research) > 0 {
			newItems := out.Dossier.Items[len(out.Dossier.Items)-len(r.Research):]
			out.HasRefuted, out.RefutedSummary = summarizeRefutedResearch(newItems)
		}
		out.Route = "gate"
		if !out.HasRefuted && (r.Verdict == Converged || r.Verdict == Degraded) {
			out.Route = "exit"
		}
		return out, nil
	})
	roast.Exits(
		wf.OnExit[RoastConverged](roast.To(merge, "design roast converged: merge research")),
		wf.OnExit[RoastDegraded](roast.To(merge, "design roast degraded: merge research")),
		wf.OnExit[RoastNotConverged](roast.To(merge, "design roast findings: merge research")),
		wf.OnExit[RoastCapped](roast.To(merge, "design roast capped: merge research")),
	)
	exitWrite := merge.To(exit, "roast research merged: check design gate").With(dossierEffects("merge")...)
	exitPlain := merge.To(exit, "no roast research: check design gate")
	gateWrite := merge.To(gate, "roast research merged: check blocking findings").With(dossierEffects("merge")...)
	gatePlain := merge.To(gate, "no roast research: check blocking findings")
	merge.Route(func(o researchDossierOut, _ wf.Ctx) wf.Edge[DossierMerge] {
		switch {
		case o.Route == "exit" && o.Added > 0:
			return exitWrite
		case o.Route == "exit":
			return exitPlain
		case o.Added > 0:
			return gateWrite
		default:
			return gatePlain
		}
	}, exitWrite, exitPlain, gateWrite, gatePlain)
	merge.Retry(wf.Attempts(1, merge.To(gate, "dossier merge failed: check blocking findings")).
		OnClass(wf.Blocked, merge.To(gate, "dossier merge blocked: check blocking findings")).
		OnClass(wf.Unavailable, merge.To(gate, "dossier merge unavailable: check blocking findings")))
	return roast, merge
}

// researchDossierInput is the optional dossier path for Design, DesignTrim,
// DesignStepBack, DesignRefine, SpecOracle, and SpecExplore.
func researchDossierInput(preflight wf.State) wf.Input {
	return wf.OptionalInput(wf.Untrusted("RESEARCH_DOSSIER_PATH", wf.OutField(preflight, "researchDossierPath")))
}

// attachResearchDossier points every initial task worker at the research
// dossier committed next to the spec. Workers read it only if it exists.
func attachResearchDossier(spec *wf.GraphSpec, plan DesignPlan, enabled bool) {
	sp := plan.SpecPathString()
	if !enabled || sp == "" {
		return
	}
	rel := path.Join(path.Dir(sp), researchDossierFile)
	for i := range spec.Nodes {
		if in, ok := spec.Nodes[i].Input.(TaskWorkerInput); ok {
			in.ResearchDossier = rel
			spec.Nodes[i].Input = in
		}
	}
}

func researchDossierInWorktree(worktree, rel string) string {
	if rel == "" {
		return ""
	}
	return path.Join(worktree, strings.TrimPrefix(rel, "./"))
}
