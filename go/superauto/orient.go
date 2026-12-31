package superauto

import (
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/alepar/super/shell"
	"github.com/alepar/super/wf"
)

const (
	OrientStatePath  = "orient/state.json"
	OrientLedgerPath = "orient/ledger.md"
	maxOrientVisits  = 7 // caps MaxWaves=6 + 1 safety margin
)

// Top-level Orient phase state markers.
type (
	OrientScope          struct{}
	OrientPrepWave       struct{}
	OrientGraph          struct{}
	OrientWaveAccumulate struct{}
	OrientSynthesize     struct{}
	OrientCompile        struct{}
)

// OrientScopeOut is the typed output of OrientScope.
type OrientScopeOut struct {
	SourcesSurveyed []SourceSurveyEntry `json:"sourcesSurveyed" description:"Available discovery sources (MCP servers/namespaces, CLIs, doc indexes, web) evaluated, whether each was used, and why."`
	DirectFindings  []ResearchFinding   `json:"directFindings,omitempty" description:"Cited findings already settled during the initial discovery pass (non-spike items only)."`
	Threads         []ResearchItem      `json:"threads" description:"Focused follow-up research threads for Wave 1 (0..ITEM_CAP); [] when orientation is settled in OrientScope."`
	QuickSummary    *OrientationSummary `json:"quickSummary,omitempty" description:"Required when threads is []; decision-oriented OrientationSummary for the 1-turn fast path."`
	Rationale       string              `json:"rationale" maxlen:"2000" description:"Why these follow-up threads (or none) were selected."`
}

// OrientSynthesizeOut is the typed output of OrientSynthesize.
type OrientSynthesizeOut struct {
	Action            string              `json:"action" maxlen:"16" description:"done when orientation is ready for Design, or continue (orient=deep only, when WAVE_NUM < MAX_WAVES) to run another parallel discovery wave."`
	Summary           *OrientationSummary `json:"summary,omitempty" description:"Required when action is done; synthesized OrientationSummary."`
	Threads           []ResearchItem      `json:"threads,omitempty" description:"Required when action is continue (1..ITEM_CAP follow-up research items for the next wave)."`
	GapRationale      string              `json:"gapRationale,omitempty" maxlen:"1500" description:"Required when action is continue; concrete high-leverage gap or second-hop lead justifying another wave."`
	AdditionalSources []SourceSurveyEntry `json:"additionalSources,omitempty" description:"Any additional discovery tools or sources evaluated during synthesis."`
}

// OrientExploredThread records a prior wave thread in the orientation ledger
// so Wave 2+ scouts and OrientSynthesize avoid repeating explored queries.
type OrientExploredThread struct {
	Wave     int             `json:"wave"`
	ID       string          `json:"id"`
	Kind     ResearchKind    `json:"kind"`
	Trigger  ResearchTrigger `json:"trigger"`
	Question string          `json:"question"`
	Status   ResearchStatus  `json:"status"`
}

// OrientState is the persistent cross-wave accumulator written to
// {records}/orient/state.json and rendered to {records}/orient/ledger.md.
type OrientState struct {
	WavesCompleted  int                    `json:"wavesCompleted"`
	NextID          int                    `json:"nextId"`
	SpikesUsed      int                    `json:"spikesUsed"`
	SourcesSurveyed []SourceSurveyEntry    `json:"sourcesSurveyed"`
	Items           []ResearchFinding      `json:"items"`
	ExploredThreads []OrientExploredThread `json:"exploredThreads,omitempty"`
}

type orientWavePrepOut struct {
	WaveNum          int            `json:"waveNum"`
	MaxWaves         int            `json:"maxWaves"`
	ItemCap          int            `json:"itemCap"`
	Threads          []ResearchItem `json:"threads"`
	SpikesAllocated  int            `json:"spikesAllocated"`
	RemainingSpikes  int            `json:"remainingSpikes"`
	InitialStateJSON string         `json:"initialStateJson"`
	InitialLedgerMD  string         `json:"initialLedgerMd"`
}

type orientAccumulateOut struct {
	WaveNum         int         `json:"waveNum"`
	MaxWaves        int         `json:"maxWaves"`
	ItemCap         int         `json:"itemCap"`
	RemainingSpikes int         `json:"remainingSpikes"`
	State           OrientState `json:"state"`
	StateJSON       string      `json:"stateJson"`
	LedgerMD        string      `json:"ledgerMd"`
}

// OrientWorkerInput is the input of orient-scout-forked, orient-scout, and orient-spike.
type OrientWorkerInput struct {
	Item       ResearchItem `json:"item"`
	WaveNum    int          `json:"waveNum"`
	Slug       string       `json:"slug"`
	BaseCommit string       `json:"baseCommit" pattern:"^[a-f0-9]{40}([a-f0-9]{24})?$"`
	Workspace  string       `json:"workspace"`
	Goal       string       `json:"goal,omitempty"`
	NFR        string       `json:"nfr,omitempty"`
	Network    string       `json:"network,omitempty"`
}

type orientWorkerPrep struct {
	ItemID        string `json:"itemId" pattern:"^R[1-9][0-9]*$"`
	WaveNum       int    `json:"waveNum"`
	SpikeKey      string `json:"spikeKey,omitempty" pattern:"^[A-Za-z0-9][A-Za-z0-9._-]*$|^$"`
	Kind          string `json:"kind"`
	Trigger       string `json:"trigger"`
	Question      string `json:"question"`
	Hypothesis    string `json:"hypothesis,omitempty"`
	CheapestCheck string `json:"cheapestCheck"`
	KillCriteria  string `json:"killCriteria"`
	ScopePaths    string `json:"scopePaths,omitempty"`
	Workspace     string `json:"workspace" pattern:"^[^-\\x00\\n][^\\x00\\n]*$"`
	Goal          string `json:"goal,omitempty"`
	NFR           string `json:"nfr,omitempty"`
	Network       string `json:"network,omitempty"`
	SpikeWorktree string `json:"spikeWorktree,omitempty" pattern:"^[^-\\x00\\n][^\\x00\\n]*$|^$"`
	BaseCommit    string `json:"baseCommit,omitempty" pattern:"^[a-f0-9]{40}([a-f0-9]{24})?$|^$"`
}

// ---- Validation checks ----

func checkOrientScopeOut(o OrientScopeOut, itemCap, spikeCap int) error {
	if o.SourcesSurveyed == nil && strings.TrimSpace(o.Rationale) == "" {
		return fmt.Errorf("sourcesSurveyed and rationale are required")
	}
	if o.SourcesSurveyed == nil {
		return fmt.Errorf("sourcesSurveyed is required (use [] if no discovery sources exist)")
	}
	if strings.TrimSpace(o.Rationale) == "" {
		return fmt.Errorf("rationale is required")
	}
	if err := checkSourceSurveyEntries(o.SourcesSurveyed); err != nil {
		return err
	}
	seenDirect := map[string]bool{}
	for i, f := range o.DirectFindings {
		if f.Kind == ResearchSpike {
			return fmt.Errorf("directFindings[%d] (%s): spikes must be dispatched via threads, not directFindings", i, f.ID)
		}
		if err := checkResearchFinding(f, false); err != nil {
			return fmt.Errorf("directFindings[%d] (%s): %w", i, f.ID, err)
		}
		if seenDirect[f.ID] {
			return fmt.Errorf("directFindings[%d]: duplicate id %q", i, f.ID)
		}
		seenDirect[f.ID] = true
	}
	if err := checkResearchItems(o.Threads, itemCap, spikeCap); err != nil {
		return err
	}
	if len(o.Threads) == 0 {
		if o.QuickSummary == nil {
			return fmt.Errorf("quickSummary is required when threads is []")
		}
		if err := checkOrientationSummary(*o.QuickSummary); err != nil {
			return fmt.Errorf("quickSummary: %w", err)
		}
	} else if o.QuickSummary != nil {
		if err := checkOrientationSummary(*o.QuickSummary); err != nil {
			return fmt.Errorf("quickSummary: %w", err)
		}
	}
	return nil
}

func checkOrientSynthesizeOut(o OrientSynthesizeOut, depth string, waveNum, maxWaves, itemCap, remainingSpikes int) error {
	if err := checkSourceSurveyEntries(o.AdditionalSources); err != nil {
		return fmt.Errorf("additionalSources: %w", err)
	}
	switch strings.TrimSpace(o.Action) {
	case "continue":
		if depth != string(DepthDeep) {
			return fmt.Errorf("action \"continue\" is only allowed when orient=deep (current orient=%s); set action to \"done\" and populate summary", depth)
		}
		if waveNum >= maxWaves {
			return fmt.Errorf("action \"continue\" is not allowed at wave %d/%d (max waves reached); set action to \"done\" with stopReason \"wave-cap\" and populate summary", waveNum, maxWaves)
		}
		if len(o.Threads) == 0 {
			return fmt.Errorf("threads must contain 1 to %d items when action is \"continue\"", itemCap)
		}
		if err := checkResearchItems(o.Threads, itemCap, remainingSpikes); err != nil {
			return err
		}
		if strings.TrimSpace(o.GapRationale) == "" {
			return fmt.Errorf("gapRationale is required when action is \"continue\"")
		}
		return nil
	case "done":
		if o.Summary == nil {
			return fmt.Errorf("summary is required when action is \"done\"")
		}
		if err := checkOrientationSummary(*o.Summary); err != nil {
			return fmt.Errorf("summary: %w", err)
		}
		return nil
	default:
		return fmt.Errorf("action %q: want \"done\" or \"continue\"", o.Action)
	}
}

func exampleOrientationSummary(stopReason string) *OrientationSummary {
	return &OrientationSummary{
		Summary:         "Repository-local CLI flag addition; no external services or prior RFCs apply.",
		SourcesSurveyed: []SourceSurveyEntry{{Source: "repo docs/plans", Used: true, Reason: "Checked prior specs and ADRs; none overlap."}},
		WavesCompleted:  0,
		StopReason:      stopReason,
	}
}

func orientScopeCheck[S any](preflight *wf.Compute[S, preflightInfo]) wf.Check[OrientScopeOut] {
	return wf.Checkf("orient-scope", func(o OrientScopeOut, c wf.Ctx) error {
		itemCap, spikeCap := 5, 2
		if c != nil && preflight != nil {
			if pf := wf.ComputedOf(c, preflight); pf.OrientEnabled {
				itemCap, spikeCap = pf.OrientItemCap, pf.OrientSpikeCap
			}
		}
		return checkOrientScopeOut(o, itemCap, spikeCap)
	}).
		Accepts(OrientScopeOut{
			SourcesSurveyed: []SourceSurveyEntry{{Source: "repo docs/plans", Used: true, Reason: "Checked prior specs."}},
			Threads:         []ResearchItem{},
			QuickSummary:    exampleOrientationSummary("scope-settled"),
			Rationale:       "Self-contained repository change with no external or org prior art.",
		}).
		Accepts(OrientScopeOut{
			SourcesSurveyed: []SourceSurveyEntry{{Source: "service-catalog MCP", Used: true, Reason: "Found candidate auth service."}},
			Threads:         []ResearchItem{exampleResearchItem()},
			Rationale:       "Verify auth service contract before designing.",
		}).
		Refuses(OrientScopeOut{
			SourcesSurveyed: []SourceSurveyEntry{},
			Threads:         []ResearchItem{},
			Rationale:       "Missing quickSummary on fast path.",
		}, "quickSummary is required when threads is []")
}

func orientSynthesizeCheck[PF any](
	preflight *wf.Compute[PF, preflightInfo],
	accum *wf.Compute[OrientWaveAccumulate, orientAccumulateOut],
) wf.Check[OrientSynthesizeOut] {
	return wf.Checkf("orient-synthesize", func(o OrientSynthesizeOut, c wf.Ctx) error {
		depth := string(DepthDeep)
		waveNum, maxWaves, itemCap, remSpikes := 1, 6, 6, 4
		if c != nil && preflight != nil {
			if pf := wf.ComputedOf(c, preflight); pf.OrientEnabled {
				depth = pf.OrientDepth
				maxWaves = pf.OrientMaxWaves
				itemCap = pf.OrientItemCap
				remSpikes = pf.OrientSpikeCap
			}
		}
		if c != nil && accum != nil {
			if a := wf.ComputedOf(c, accum); a.WaveNum > 0 {
				waveNum = a.WaveNum
				maxWaves = a.MaxWaves
				itemCap = a.ItemCap
				remSpikes = a.RemainingSpikes
			}
		}
		return checkOrientSynthesizeOut(o, depth, waveNum, maxWaves, itemCap, remSpikes)
	}).
		Accepts(OrientSynthesizeOut{
			Action:  "done",
			Summary: exampleOrientationSummary("saturated"),
		}).
		Accepts(OrientSynthesizeOut{
			Action:       "continue",
			Threads:      []ResearchItem{exampleResearchItem()},
			GapRationale: "Wave 1 RFC-12 points to replacement service in RFC-19; inspect RFC-19 contract.",
		}).
		Refuses(OrientSynthesizeOut{
			Action: "done",
		}, "summary is required when action is \"done\"")
}

// ---- Multi-wave state accumulation & ledger rendering (pure) ----

func mergeSourcesSurveyed(existing, added []SourceSurveyEntry) []SourceSurveyEntry {
	if len(existing) == 0 && len(added) == 0 {
		return []SourceSurveyEntry{}
	}
	out := make([]SourceSurveyEntry, 0, len(existing)+len(added))
	indexByKey := make(map[string]int, len(existing)+len(added))
	add := func(e SourceSurveyEntry) {
		src := strings.TrimSpace(e.Source)
		if src == "" {
			return
		}
		e.Source = src
		e.Reason = strings.TrimSpace(e.Reason)
		key := strings.ToLower(src)
		if idx, ok := indexByKey[key]; ok {
			if e.Used && !out[idx].Used {
				out[idx].Used = true
			}
			if e.Reason != "" && (out[idx].Reason == "" || e.Used) {
				out[idx].Reason = e.Reason
			}
			return
		}
		indexByKey[key] = len(out)
		out = append(out, e)
	}
	for _, e := range existing {
		add(e)
	}
	for _, e := range added {
		add(e)
	}
	return out
}

var (
	bracketCitationSpanRE = regexp.MustCompile(`\[[^\[\]]+\]`)
	citationIDTokenRE     = regexp.MustCompile(`\b[A-Za-z]+[0-9]+\b`)
)

func normalizeDirectFindings(direct []ResearchFinding) ([]ResearchFinding, map[string]string) {
	if len(direct) == 0 {
		return nil, nil
	}
	out := make([]ResearchFinding, len(direct))
	idMap := make(map[string]string, len(direct))
	for i, f := range direct {
		oldID := strings.TrimSpace(f.ID)
		newID := "R" + strconv.Itoa(i+1)
		if oldID != "" {
			idMap[oldID] = newID
		}
		f.ID = newID
		f.Source = "orient"
		out[i] = f
	}
	return out, idMap
}

func rewriteCitationString(text string, idMap map[string]string) string {
	if text == "" || len(idMap) == 0 {
		return text
	}
	return bracketCitationSpanRE.ReplaceAllStringFunc(text, func(span string) string {
		return citationIDTokenRE.ReplaceAllStringFunc(span, func(tok string) string {
			if mapped, ok := idMap[tok]; ok {
				return mapped
			}
			return tok
		})
	})
}

func rewriteOrientationSummaryCitations(s *OrientationSummary, idMap map[string]string) {
	if s == nil || len(idMap) == 0 {
		return
	}
	changed := false
	for oldID, newID := range idMap {
		if oldID != newID {
			changed = true
			break
		}
	}
	if !changed {
		return
	}
	s.Summary = rewriteCitationString(s.Summary, idMap)
	for i := range s.ReusableParts {
		s.ReusableParts[i] = rewriteCitationString(s.ReusableParts[i], idMap)
	}
	for i := range s.PriorDesigns {
		s.PriorDesigns[i] = rewriteCitationString(s.PriorDesigns[i], idMap)
	}
	for i := range s.DesignCorrections {
		s.DesignCorrections[i] = rewriteCitationString(s.DesignCorrections[i], idMap)
	}
	for i := range s.OpenGaps {
		s.OpenGaps[i] = rewriteCitationString(s.OpenGaps[i], idMap)
	}
}

// prepareOrientWaveThreads assigns globally monotonic R{n} IDs continuing after
// priorNextID and enforces itemCap and remainingSpikes.
func prepareOrientWaveThreads(raw []ResearchItem, priorNextID, itemCap, remainingSpikes int) (threads []ResearchItem, spikesAllocated int) {
	limit := len(raw)
	if itemCap >= 0 && limit > itemCap {
		limit = itemCap
	}
	threads = make([]ResearchItem, 0, limit)
	nextID := priorNextID
	for _, it := range raw[:limit] {
		nextID++
		it.ID = "R" + strconv.Itoa(nextID)
		if it.Kind == ResearchSpike {
			if spikesAllocated >= remainingSpikes {
				it.Kind = ResearchDocsVerify
			} else {
				spikesAllocated++
			}
		}
		threads = append(threads, it)
	}
	return threads, spikesAllocated
}

func countThreadSpikes(threads []ResearchItem) int {
	n := 0
	for _, it := range threads {
		if it.Kind == ResearchSpike {
			n++
		}
	}
	return n
}

func initialOrientState(scopeOut OrientScopeOut) OrientState {
	direct, _ := normalizeDirectFindings(scopeOut.DirectFindings)
	return OrientState{
		WavesCompleted:  0,
		NextID:          len(direct),
		SpikesUsed:      0,
		SourcesSurveyed: mergeSourcesSurveyed(nil, scopeOut.SourcesSurveyed),
		Items:           direct,
	}
}

func cloneOrientState(s OrientState) OrientState {
	return OrientState{
		WavesCompleted:  s.WavesCompleted,
		NextID:          s.NextID,
		SpikesUsed:      s.SpikesUsed,
		SourcesSurveyed: slices.Clone(s.SourcesSurveyed),
		Items:           slices.Clone(s.Items),
		ExploredThreads: slices.Clone(s.ExploredThreads),
	}
}

func accumulateOrientWave(prior OrientState, waveNum int, threads []ResearchItem, waveFindings []ResearchFinding, extraSources []SourceSurveyEntry) OrientState {
	st := cloneOrientState(prior)
	st.SourcesSurveyed = mergeSourcesSurveyed(st.SourcesSurveyed, extraSources)
	byID := make(map[string]ResearchFinding, len(waveFindings))
	for _, f := range waveFindings {
		byID[f.ID] = f
	}
	for _, it := range threads {
		f, ok := byID[it.ID]
		if !ok {
			f = ResearchFinding{
				ID:          it.ID,
				Kind:        it.Kind,
				Status:      ResearchInconclusive,
				Question:    it.Question,
				Conclusion:  "research item did not run",
				Limitations: "dropped before it settled",
			}
		}
		if f.Kind == "" {
			f.Kind = it.Kind
		}
		if f.Question == "" {
			f.Question = it.Question
		}
		f.Source = "orient"
		st.NextID = max(st.NextID, researchIDNum(f.ID))
		st.Items = append(st.Items, f)
		st.ExploredThreads = append(st.ExploredThreads, OrientExploredThread{
			Wave:     waveNum,
			ID:       f.ID,
			Kind:     f.Kind,
			Trigger:  it.Trigger,
			Question: it.Question,
			Status:   f.Status,
		})
	}
	st.SpikesUsed += countThreadSpikes(threads)
	st.WavesCompleted = waveNum
	sortFindings(st.Items)
	return st
}

func renderOrientLedgerMD(st OrientState, depth string, waveNum, maxWaves, remainingSpikes int) string {
	var b strings.Builder
	b.WriteString("# Orientation Discovery Ledger\n\n")
	fmt.Fprintf(&b, "- Depth: `%s`\n", oneLine(depth))
	fmt.Fprintf(&b, "- Completed waves: %d / %d\n", waveNum, maxWaves)
	fmt.Fprintf(&b, "- Accumulated findings: %d (next ID: R%d)\n", len(st.Items), st.NextID+1)
	fmt.Fprintf(&b, "- Spikes used: %d (remaining spike budget: %d)\n", st.SpikesUsed, remainingSpikes)

	b.WriteString("\n## Sources Surveyed\n\n")
	if len(st.SourcesSurveyed) == 0 {
		b.WriteString("- (none recorded)\n")
	} else {
		for _, src := range st.SourcesSurveyed {
			used := "skipped"
			if src.Used {
				used = "used"
			}
			fmt.Fprintf(&b, "- **%s** (%s): %s\n", oneLine(src.Source), used, oneLine(src.Reason))
		}
	}

	b.WriteString("\n## Explored Threads (do not duplicate)\n\n")
	if len(st.ExploredThreads) == 0 {
		b.WriteString("- (none)\n")
	} else {
		for _, t := range st.ExploredThreads {
			fmt.Fprintf(&b, "- Wave %d [%s] (%s / %s, %s): %s\n",
				t.Wave, t.ID, t.Kind, t.Trigger, t.Status, oneLine(t.Question))
		}
	}

	b.WriteString("\n## Accumulated Findings\n")
	if len(st.Items) == 0 {
		b.WriteString("\n(no findings recorded)\n")
	} else {
		for _, f := range st.Items {
			fmt.Fprintf(&b, "\n### [%s] %s — %s\n\n", f.ID, f.Kind, f.Status)
			if q := strings.TrimSpace(f.Question); q != "" {
				fmt.Fprintf(&b, "Question: %s\n\n", oneLine(q))
			}
			fmt.Fprintf(&b, "Conclusion: %s\n", strings.TrimSpace(f.Conclusion))
			if len(f.DesignImplications) > 0 {
				b.WriteString("\nDesign implications:\n")
				for _, imp := range f.DesignImplications {
					fmt.Fprintf(&b, "- %s\n", oneLine(imp))
				}
			}
			if len(f.Alternatives) > 0 {
				b.WriteString("\nAlternatives compared:\n")
				for _, alt := range f.Alternatives {
					fmt.Fprintf(&b, "- %s\n", oneLine(alt))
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
			if l := strings.TrimSpace(f.Limitations); l != "" {
				fmt.Fprintf(&b, "\nLimitations: %s\n", oneLine(l))
			}
		}
	}
	return b.String()
}

// ---- Orient worker SpawnGraph & child definitions ----

func orientTemplateFor(k ResearchKind, waveNum int) string {
	if k == ResearchSpike {
		return "orient-spike"
	}
	if waveNum <= 1 {
		return "orient-scout-forked"
	}
	return "orient-scout"
}

func buildOrientGraph(items []ResearchItem, waveNum int, slug, baseCommit, workspace, goal, nfr, network string) wf.GraphSpec {
	nodes := make([]wf.NodeSpec, 0, len(items))
	for _, it := range items {
		nodes = append(nodes, wf.NodeSpec{
			ID:       it.ID,
			Template: orientTemplateFor(it.Kind, waveNum),
			Input: OrientWorkerInput{
				Item:       it,
				WaveNum:    waveNum,
				Slug:       slug,
				BaseCommit: baseCommit,
				Workspace:  workspace,
				Goal:       goal,
				NFR:        nfr,
				Network:    network,
			},
		})
	}
	return wf.GraphSpec{Nodes: nodes}
}

// orientSpikeWorktreePath is the wave-scoped detached throwaway worktree path:
// .worktrees/super-code/{slug}-spike-w{wave}-{id}.
func orientSpikeWorktreePath(slug string, waveNum int, itemID string) string {
	return path.Join(".worktrees/super-code", fmt.Sprintf("%s-spike-w%d-%s", slug, waveNum, strings.ToLower(itemID)))
}

func orientSpikeKey(waveNum int, itemID string) string {
	if waveNum <= 0 {
		waveNum = 1
	}
	return fmt.Sprintf("w%d-%s", waveNum, itemID)
}

func orientSpikeLogRecord(keyTemplate string) string {
	return "orient/spikes/" + keyTemplate + ".log"
}

func prepOrientWorker(in OrientWorkerInput) orientWorkerPrep {
	ws := strings.TrimSpace(in.Workspace)
	if ws == "" {
		ws = "."
	}
	wave := in.WaveNum
	if wave <= 0 {
		wave = 1
	}
	p := orientWorkerPrep{
		ItemID:        in.Item.ID,
		WaveNum:       wave,
		Kind:          string(in.Item.Kind),
		Trigger:       string(in.Item.Trigger),
		Question:      in.Item.Question,
		Hypothesis:    in.Item.Hypothesis,
		CheapestCheck: in.Item.CheapestCheck,
		KillCriteria:  in.Item.KillCriteria,
		ScopePaths:    strings.Join(in.Item.ScopePaths, "\n"),
		Workspace:     ws,
		Goal:          in.Goal,
		NFR:           in.NFR,
		Network:       in.Network,
	}
	if in.Item.Kind == ResearchSpike {
		p.SpikeKey = orientSpikeKey(wave, in.Item.ID)
		p.SpikeWorktree = orientSpikeWorktreePath(in.Slug, wave, in.Item.ID)
		p.BaseCommit = in.BaseCommit
	}
	return p
}

func failedOrientFinding(p orientWorkerPrep, why string) ResearchFinding {
	return ResearchFinding{
		ID:          p.ItemID,
		Kind:        ResearchKind(p.Kind),
		Status:      ResearchInconclusive,
		Question:    p.Question,
		Conclusion:  "orientation worker did not finish",
		Limitations: why,
		Source:      "orient",
	}
}

func observeOrientSpikeLog() wf.Observation[shell.Result] {
	return shell.Observe(shell.Run(
		"bash", "-c",
		`if [ -s "$1" ]; then printf present; else printf absent; fi`,
		"check-orient-spike-log",
		inRecords(orientSpikeLogRecord("{spikeKey}")),
	).In("."))
}

func orientSpikeWorktreeAddEffect() wf.Effect {
	return shell.Effect(
		wf.KeyWith("orient-spike-wt-add", wf.Template("{spikeKey}")),
		shell.RunWith("bash", "-c", spikeWorktreeAddScript, "orient-spike-wt-add", wf.PathText("{spikeWorktree}"), wf.Template("{baseCommit}")),
	)
}

func orientSpikeWorktreeRemoveEffect(stage string) wf.Effect {
	return shell.Effect(
		wf.KeyWith("orient-spike-wt-remove-"+stage, wf.Template("{spikeKey}")),
		shell.RunWith("bash", "-c", spikeWorktreeRemoveScript, "orient-spike-wt-remove", wf.PathText("{spikeWorktree}")),
	)
}

func orientWorkerPrompt(assets wf.AssetSet, state, section string, prep wf.State, extra ...wf.Input) wf.Prompt {
	inputs := []wf.Input{
		wf.Label("ITEM_ID", wf.OutField(prep, "itemId")),
		wf.As("WAVE_NUM", wf.OutField(prep, "waveNum")),
		wf.Label("KIND", wf.OutField(prep, "kind")),
		wf.Label("TRIGGER", wf.OutField(prep, "trigger")),
		wf.Untrusted("QUESTION", wf.OutField(prep, "question")),
		wf.OptionalInput(wf.Untrusted("HYPOTHESIS", wf.OutField(prep, "hypothesis"))),
		wf.Untrusted("CHEAPEST_CHECK", wf.OutField(prep, "cheapestCheck")),
		wf.Untrusted("KILL_CRITERIA", wf.OutField(prep, "killCriteria")),
		wf.OptionalInput(wf.Untrusted("SCOPE_PATHS", wf.OutField(prep, "scopePaths"))),
		wf.BoundPath("WORKSPACE", "{workspace}"),
		wf.OptionalInput(wf.Untrusted("GOAL", wf.OutField(prep, "goal"))),
		wf.OptionalInput(wf.Untrusted("NFR", wf.OutField(prep, "nfr"))),
		wf.OptionalInput(wf.Untrusted("NETWORK", wf.OutField(prep, "network"))),
	}
	return tieredPromptTemplate(state, assets.File("super-code/orient-prompt.tmpl.md"), append(inputs, extra...)...).Section(section)
}

func orientFindingIDCheck(prep func(wf.Ctx) (orientWorkerPrep, bool), logObs *wf.Observation[shell.Result]) wf.Check[ResearchFinding] {
	ck := wf.Checkf("orient-finding", func(f ResearchFinding, c wf.Ctx) error {
		if c != nil {
			if p, ok := prep(c); ok {
				if f.ID != p.ItemID {
					return fmt.Errorf("id %q must equal ITEM_ID %q", f.ID, p.ItemID)
				}
				if string(f.Kind) != p.Kind {
					return fmt.Errorf("kind %q must equal KIND %q", f.Kind, p.Kind)
				}
			}
		}
		present := false
		if logObs != nil && c != nil && f.Kind == ResearchSpike && f.Status != ResearchInconclusive {
			res, err := wf.Observed(c, *logObs)
			present = err == nil && res.Exit == 0 && strings.TrimSpace(res.Stdout) == "present"
		}
		return checkResearchFinding(f, present)
	})
	if logObs != nil {
		ck = ck.Observes(*logObs)
	}
	return ck.Accepts(exampleResearchFinding()).
		Refuses(ResearchFinding{ID: "R1", Kind: ResearchDocsVerify, Status: ResearchVerified, Conclusion: "x", DesignImplications: []string{"y"}}, "a verified finding needs at least one citation")
}

// orientScoutChild builds "orient-scout-forked" (when forkUpstream != nil) and
// "orient-scout" (Wave 2+, bound to {records}/orient/ledger.md).
// Explicitly omits wf.MCPNone() and wf.MCPDefault() so MCPModeInherit applies.
func orientScoutChild(assets wf.AssetSet, defName string, forkUpstream wf.State) *wf.Def {
	type (
		OrientScoutPrep   struct{}
		OrientScoutWorker struct{}
		OrientScoutDone   struct{}
		OrientScoutFailed struct{}
	)
	d := wf.New(defName)
	d.OnFailureAs(wf.Uncertain, wf.Blocked)
	prep := wf.NewCompute[OrientScoutPrep](d, func(c wf.Ctx) (orientWorkerPrep, error) {
		return prepOrientWorker(wf.InputOf[OrientWorkerInput](c)), nil
	})
	opts := []wf.DispatchOption{wf.ModelTier(wf.TierTop), wf.Network(), wf.Shell()}
	if forkUpstream != nil {
		opts = append(opts, wf.ForkFrom(forkUpstream))
	}
	worker := wf.NewAgent[OrientScoutWorker, ResearchFinding](d).Dispatch(opts...).Labels("orient")
	done := wf.NewTerminal[OrientScoutDone](d, wf.Success)
	failed := wf.NewTerminal[OrientScoutFailed](d, wf.Stopped)

	prep.Retry(wf.Attempts(1, prep.To(failed, "orient scout prepare failed")))
	prep.ThenTo(worker, "orient scout item ready")

	extra := []wf.Input{
		wf.Forked(),
		wf.BoundPath("ORIENT_LEDGER_PATH", inRecords(OrientLedgerPath)),
	}
	worker.Spec(
		orientWorkerPrompt(assets, stateOf(d, "OrientScoutWorker")+"-{itemId}", "scout", prep, extra...),
		wf.Attempts(1, worker.To(failed, "orient scout worker exhausted")).
			OnClass(wf.Blocked, worker.To(failed, "orient scout worker blocked")).
			OnClass(wf.Unavailable, worker.To(failed, "orient scout worker unavailable")),
		orientFindingIDCheck(func(c wf.Ctx) (orientWorkerPrep, bool) {
			p := wf.ComputedOf(c, prep)
			return p, p.ItemID != ""
		}, nil),
	)
	worker.ThenTo(done, "orient finding submitted")

	wf.Yield(done, func(c wf.Ctx) ResearchFinding {
		f := wf.OutputOf(c, worker)
		f.Source = "orient"
		return f
	})
	wf.Yield(failed, func(c wf.Ctx) ResearchFinding {
		return failedOrientFinding(prepOrientWorker(wf.InputOf[OrientWorkerInput](c)), "orient scout worker failed or was blocked")
	})
	return wf.Typed[OrientWorkerInput, ResearchFinding](d).Def()
}

// orientSpikeChild builds "orient-spike":
// OrientSpikePrepare -> (detached worktree add) -> OrientSpikeWorker ->
// (worktree remove on every exit edge) -> OrientSpikeCleanup -> OrientSpikeDone.
// Explicitly omits wf.MCPNone() and wf.MCPDefault() so MCPModeInherit applies.
func orientSpikeChild(assets wf.AssetSet) *wf.Def {
	type (
		OrientSpikePrepare struct{}
		OrientSpikeWorker  struct{}
		OrientSpikeCleanup struct{}
		OrientSpikeDone    struct{}
	)
	d := wf.New("orient-spike")
	d.OnFailureAs(wf.Uncertain, wf.Blocked)
	prep := wf.NewCompute[OrientSpikePrepare](d, func(c wf.Ctx) (orientWorkerPrep, error) {
		p := prepOrientWorker(wf.InputOf[OrientWorkerInput](c))
		if !isCommitID(p.BaseCommit) {
			return p, fmt.Errorf("spike %s has no base commit", p.ItemID)
		}
		return p, nil
	})
	worker := wf.NewAgent[OrientSpikeWorker, ResearchFinding](d).
		Dispatch(wf.ModelTier(wf.TierTop), wf.Writable(), wf.Shell(), wf.Network()).
		Labels("orient")
	cleanup := wf.NewCompute[OrientSpikeCleanup](d, func(c wf.Ctx) (ResearchFinding, error) {
		p := prepOrientWorker(wf.InputOf[OrientWorkerInput](c))
		if f := wf.OutputOf(c, worker); f.ID != "" {
			f.Source = "orient"
			return f, nil
		}
		return failedOrientFinding(p, "orient spike worker failed or was blocked; its worktree was removed"), nil
	})
	done := wf.NewTerminal[OrientSpikeDone](d, wf.Success)

	prep.Retry(wf.Attempts(1, prep.To(cleanup, "orient spike prepare failed").With(orientSpikeWorktreeRemoveEffect("prepare"))))
	prep.Then(prep.To(worker, "orient spike worktree ready").With(orientSpikeWorktreeAddEffect()))

	logObs := observeOrientSpikeLog()
	worker.Spec(
		orientWorkerPrompt(assets, stateOf(d, "OrientSpikeWorker")+"-{itemId}", "spike", prep,
			wf.BoundPath("SPIKE_WORKTREE", "{spikeWorktree}"),
			wf.BoundPath("SPIKE_LOG_PATH", inRecords(orientSpikeLogRecord("{spikeKey}"))),
		),
		wf.Attempts(1, worker.To(cleanup, "orient spike worker exhausted: remove worktree").With(orientSpikeWorktreeRemoveEffect("exhausted"))).
			OnClass(wf.Blocked, worker.To(cleanup, "orient spike worker blocked: remove worktree").With(orientSpikeWorktreeRemoveEffect("blocked"))).
			OnClass(wf.Unavailable, worker.To(cleanup, "orient spike worker unavailable: remove worktree").With(orientSpikeWorktreeRemoveEffect("unavailable"))),
		orientFindingIDCheck(func(c wf.Ctx) (orientWorkerPrep, bool) {
			p := wf.ComputedOf(c, prep)
			return p, p.ItemID != ""
		}, &logObs),
	)
	worker.Then(worker.To(cleanup, "orient spike finding submitted: remove worktree").With(orientSpikeWorktreeRemoveEffect("done")))
	cleanup.ThenTo(done, "orient spike settled")

	wf.Yield(done, func(c wf.Ctx) ResearchFinding { return wf.ComputedOf(c, cleanup) })
	return wf.Typed[OrientWorkerInput, ResearchFinding](d).Def()
}

// ---- Parent wiring ----

type orientStages struct {
	scope   *wf.Agent[OrientScope, OrientScopeOut]
	compile *wf.Compute[OrientCompile, researchDossierOut]
}

func writeInitialOrientWaveRecordsEffects() []wf.Effect {
	return []wf.Effect{
		shell.Effect(
			wf.KeyWith("orient-init-state-json", wf.Template("{slug}"), wf.Template("{run}")),
			shell.RunWith("bash", "-c", atomicWriteRecordScript, "orient-init-state-json", effectRecordPath(OrientStatePath)).WithStdinTemplate(wf.Template("{initialStateJson}")),
		),
		shell.Effect(
			wf.KeyWith("orient-init-ledger-md", wf.Template("{slug}"), wf.Template("{run}")),
			shell.RunWith("bash", "-c", atomicWriteRecordScript, "orient-init-ledger-md", effectRecordPath(OrientLedgerPath)).WithStdinTemplate(wf.Template("{initialLedgerMd}")),
		),
	}
}

func writeOrientWaveRecordsEffects() []wf.Effect {
	return []wf.Effect{
		shell.Effect(
			wf.KeyWith("orient-state-json", wf.Template("{slug}"), wf.Template("{run}"), wf.Template("{waveNum}")),
			shell.RunWith("bash", "-c", atomicWriteRecordScript, "orient-state-json", effectRecordPath(OrientStatePath)).WithStdinTemplate(wf.Template("{stateJson}")),
		),
		shell.Effect(
			wf.KeyWith("orient-ledger-md", wf.Template("{slug}"), wf.Template("{run}"), wf.Template("{waveNum}")),
			shell.RunWith("bash", "-c", atomicWriteRecordScript, "orient-ledger-md", effectRecordPath(OrientLedgerPath)).WithStdinTemplate(wf.Template("{ledgerMd}")),
		),
	}
}

func buildCompiledOrientDossier(
	scopeOut OrientScopeOut,
	wavesSettled int,
	accumState OrientState,
	synthDone bool,
	synthOut OrientSynthesizeOut,
) ResearchDossier {
	// 1. 1-turn fast path from OrientScope (len(Threads) == 0 && QuickSummary != nil).
	if wavesSettled == 0 && len(scopeOut.Threads) == 0 && scopeOut.QuickSummary != nil {
		items, idMap := normalizeDirectFindings(scopeOut.DirectFindings)
		summary := *cloneOrientationSummary(scopeOut.QuickSummary)
		rewriteOrientationSummaryCitations(&summary, idMap)
		summary.SourcesSurveyed = mergeSourcesSurveyed(scopeOut.SourcesSurveyed, summary.SourcesSurveyed)
		summary.WavesCompleted = 0
		if !containsStopReason(summary.StopReason) {
			summary.StopReason = "scope-settled"
		}
		return ResearchDossier{
			Version:     2,
			SourceStage: "orient",
			Orientation: &summary,
			Items:       items,
		}
	}

	// 2. Normal completion after 1..N discovery waves via OrientSynthesize.
	if synthDone && synthOut.Summary != nil {
		summary := *cloneOrientationSummary(synthOut.Summary)
		mergedSources := mergeSourcesSurveyed(accumState.SourcesSurveyed, synthOut.AdditionalSources)
		summary.SourcesSurveyed = mergeSourcesSurveyed(mergedSources, summary.SourcesSurveyed)
		summary.WavesCompleted = accumState.WavesCompleted
		if !containsStopReason(summary.StopReason) {
			summary.StopReason = "saturated"
		}
		return ResearchDossier{
			Version:     2,
			SourceStage: "orient",
			Orientation: &summary,
			Items:       slices.Clone(accumState.Items),
		}
	}

	// 3. Degraded fallback: preserve all collected findings and surveyed sources.
	var items []ResearchFinding
	var sources []SourceSurveyEntry
	wavesCompleted := 0
	if wavesSettled > 0 {
		items = slices.Clone(accumState.Items)
		sources = slices.Clone(accumState.SourcesSurveyed)
		wavesCompleted = accumState.WavesCompleted
	} else {
		items, _ = normalizeDirectFindings(scopeOut.DirectFindings)
		sources = mergeSourcesSurveyed(nil, scopeOut.SourcesSurveyed)
	}
	summaryText := fmt.Sprintf("Orientation ended degraded after %d completed wave(s) with %d recorded finding(s); review the findings ledger below before designing.", wavesCompleted, len(items))
	if r := strings.TrimSpace(scopeOut.Rationale); r != "" && len(items) == 0 {
		summaryText = fmt.Sprintf("Orientation ended degraded after %d completed wave(s) (%s).", wavesCompleted, oneLine(truncateTail(r, 400)))
	}
	return ResearchDossier{
		Version:     2,
		SourceStage: "orient",
		Orientation: &OrientationSummary{
			Summary:         summaryText,
			SourcesSurveyed: sources,
			WavesCompleted:  wavesCompleted,
			StopReason:      "degraded",
		},
		Items: items,
	}
}

// addOrientPhase declares the pre-design orientation and prior-art discovery
// phase between Workspace/BaselineSuiteRoute and Design.
func addOrientPhase[PF any](
	d *wf.Def,
	assets wf.AssetSet,
	preflight *wf.Compute[PF, preflightInfo],
	goalP, nfrP, slugP wf.Param,
	design wf.State,
) orientStages {
	orientWaves := d.Counter("orient_waves")
	orientWaveSettled := d.Counter("orientWaveSettled")
	orientSynthDone := d.Counter("orientSynthDone")

	// All Orient agent states omit wf.MCPNone() and wf.MCPDefault() so MCPModeInherit applies.
	scope := wf.NewAgent[OrientScope, OrientScopeOut](d).
		Dispatch(wf.ModelTier(wf.TierTop), wf.Network(), wf.Shell()).
		Labels("design", "orient")

	var prepWave *wf.Compute[OrientPrepWave, orientWavePrepOut]
	var accum *wf.Compute[OrientWaveAccumulate, orientAccumulateOut]
	var synthesize *wf.Agent[OrientSynthesize, OrientSynthesizeOut]

	prepWave = wf.NewCompute[OrientPrepWave](d, func(c wf.Ctx) (orientWavePrepOut, error) {
		pf := wf.ComputedOf(c, preflight)
		waveNum := 1 + c.Count(orientWaves)
		var rawThreads []ResearchItem
		var priorNextID, usedSpikes int
		var initialStateJSON, initialLedgerMD string
		if waveNum == 1 {
			sc := wf.OutputOf(c, scope)
			initState := initialOrientState(sc)
			rawThreads = sc.Threads
			priorNextID = initState.NextID
			usedSpikes = 0
			remInit := max(pf.OrientSpikeCap, 0)
			rawInit, _ := json.MarshalIndent(initState, "", "  ")
			initialStateJSON = string(rawInit) + "\n"
			initialLedgerMD = renderOrientLedgerMD(initState, pf.OrientDepth, 0, pf.OrientMaxWaves, remInit)
		} else {
			prev := wf.ComputedOf(c, accum).State
			rawThreads = wf.OutputOf(c, synthesize).Threads
			priorNextID = prev.NextID
			usedSpikes = prev.SpikesUsed
		}
		remBefore := max(pf.OrientSpikeCap-usedSpikes, 0)
		threads, spikesAlloc := prepareOrientWaveThreads(rawThreads, priorNextID, pf.OrientItemCap, remBefore)
		return orientWavePrepOut{
			WaveNum:          waveNum,
			MaxWaves:         pf.OrientMaxWaves,
			ItemCap:          pf.OrientItemCap,
			Threads:          threads,
			SpikesAllocated:  spikesAlloc,
			RemainingSpikes:  max(remBefore-spikesAlloc, 0),
			InitialStateJSON: initialStateJSON,
			InitialLedgerMD:  initialLedgerMD,
		}, nil
	})

	graph := wf.NewSpawnGraph[OrientGraph](d, func(c wf.Ctx) (wf.GraphSpec, error) {
		pf := wf.ComputedOf(c, preflight)
		pw := wf.ComputedOf(c, prepWave)
		return buildOrientGraph(
			pw.Threads,
			pw.WaveNum,
			c.Param(slugP),
			pf.BaseCommit,
			pf.WorktreePath,
			strings.TrimSpace(c.Param(goalP)),
			pf.NFR,
			pf.Network,
		), nil
	}).
		Template("orient-scout-forked", orientScoutChild(assets, "orient-scout-forked", scope)).
		Template("orient-scout", orientScoutChild(assets, "orient-scout", nil)).
		Template("orient-spike", orientSpikeChild(assets)).
		Bounds(wf.GraphBounds{MaxNodes: maxResearchCap, MaxDepth: 2, MaxExpandRounds: 1}).
		Parallel(4).
		OnSiblingFailure(wf.ContinueSiblings).
		TrackProgress("orient").
		Labels("design", "orient")

	accum = wf.NewCompute[OrientWaveAccumulate](d, func(c wf.Ctx) (orientAccumulateOut, error) {
		pf := wf.ComputedOf(c, preflight)
		pw := wf.ComputedOf(c, prepWave)
		var baseState OrientState
		var extraSources []SourceSurveyEntry
		if pw.WaveNum <= 1 {
			baseState = initialOrientState(wf.OutputOf(c, scope))
		} else {
			baseState = wf.ComputedOf(c, accum).State
			extraSources = wf.OutputOf(c, synthesize).AdditionalSources
		}
		waveFindings := collectWaveFindings(pw.Threads, wf.GraphJoined(c, graph), "orient")
		nextState := accumulateOrientWave(baseState, pw.WaveNum, pw.Threads, waveFindings, extraSources)
		remSpikes := max(pf.OrientSpikeCap-nextState.SpikesUsed, 0)
		rawState, _ := json.MarshalIndent(nextState, "", "  ")
		ledgerMD := renderOrientLedgerMD(nextState, pf.OrientDepth, pw.WaveNum, pf.OrientMaxWaves, remSpikes)
		return orientAccumulateOut{
			WaveNum:         pw.WaveNum,
			MaxWaves:        pf.OrientMaxWaves,
			ItemCap:         pf.OrientItemCap,
			RemainingSpikes: remSpikes,
			State:           nextState,
			StateJSON:       string(rawState) + "\n",
			LedgerMD:        ledgerMD,
		}, nil
	})

	synthesize = wf.NewAgent[OrientSynthesize, OrientSynthesizeOut](d).
		Dispatch(wf.ModelTier(wf.TierTop), wf.Network(), wf.Shell()).
		Labels("design", "orient")

	compile := wf.NewCompute[OrientCompile](d, func(c wf.Ctx) (researchDossierOut, error) {
		dossier := buildCompiledOrientDossier(
			wf.OutputOf(c, scope),
			c.Count(orientWaveSettled),
			wf.ComputedOf(c, accum).State,
			c.Count(orientSynthDone) > 0,
			wf.OutputOf(c, synthesize),
		)
		return dossierOut(dossier, len(dossier.Items)), nil
	})

	// 1. OrientScope
	scopeInputs := []wf.Input{
		wf.Untrusted("GOAL", goalP),
		wf.OptionalInput(wf.Untrusted("NFR", nfrP)),
		wf.BoundPath("WORKSPACE", "{integrationWorktree}"),
		wf.Label("ORIENT_DEPTH", wf.OutField(preflight, "orientDepth")),
		wf.As("ITEM_CAP", wf.OutField(preflight, "orientItemCap")),
		wf.As("SPIKE_CAP", wf.OutField(preflight, "orientSpikeCap")),
	}
	scopeInputs = append(scopeInputs, envFactInputs(preflight)...)
	scopeInputs = append(scopeInputs, commandFactInputs(preflight)...)
	scopeInputs = append(scopeInputs, wf.LastRefusal())

	scope.Spec(
		tieredPromptTemplate(
			stateOf(d, "OrientScope"),
			assets.File("super-code/orient-prompt.tmpl.md"),
			scopeInputs...,
		).Section("scope"),
		wf.Attempts(2, scope.To(design, "orient scope exhausted: design without orientation")).
			OnClass(wf.Blocked, scope.To(design, "orient scope blocked: design without orientation")).
			OnClass(wf.Unavailable, scope.To(design, "orient scope unavailable: design without orientation")),
		orientScopeCheck(preflight),
	)
	scFast := scope.To(compile, "orientation settled in scope: compile dossier")
	scWave := scope.To(prepWave, "orientation threads selected: prepare discovery wave")
	scope.Route(func(o OrientScopeOut, _ wf.Ctx) wf.Edge[OrientScope] {
		if len(o.Threads) == 0 {
			return scFast
		}
		return scWave
	}, scFast, scWave)

	// 2. OrientPrepWave
	wf.MaxVisits(wf.Const(maxOrientVisits), prepWave.To(compile, "orient wave prep visit limit reached: compile partial dossier"))
	pwWave1 := prepWave.To(graph, "orient wave 1 prepared: seed orientation ledger").With(writeInitialOrientWaveRecordsEffects()...)
	pwNext := prepWave.To(graph, "orient wave prepared")
	prepWave.Route(func(o orientWavePrepOut, _ wf.Ctx) wf.Edge[OrientPrepWave] {
		if o.WaveNum == 1 {
			return pwWave1
		}
		return pwNext
	}, pwWave1, pwNext)
	prepWave.Retry(wf.Attempts(1, prepWave.To(compile, "orient wave prep failed: compile partial dossier")).
		OnClass(wf.Blocked, prepWave.To(compile, "orient wave prep blocked: compile partial dossier")).
		OnClass(wf.Unavailable, prepWave.To(compile, "orient wave prep unavailable: compile partial dossier")))

	// 3. OrientGraph
	wf.MaxVisits(wf.Const(maxOrientVisits), graph.To(compile, "orient graph visit limit reached: compile partial dossier"))
	graph.Join(wf.AllSettled(), graph.To(accum, "orient wave settled"), graph.To(accum, "orient wave partial"))
	graph.Retry(wf.Attempts(1, graph.To(compile, "orient graph failed: compile partial dossier")).
		OnClass(wf.Blocked, graph.To(compile, "orient graph blocked: compile partial dossier")).
		OnClass(wf.Unavailable, graph.To(compile, "orient graph unavailable: compile partial dossier")))

	// 4. OrientWaveAccumulate
	wf.MaxVisits(wf.Const(maxOrientVisits), accum.To(compile, "orient accumulate visit limit reached: compile partial dossier"))
	accum.Then(accum.To(synthesize, "orient wave accumulated").
		With(orientWaveSettled.Inc()).
		With(writeOrientWaveRecordsEffects()...))
	accum.Retry(wf.Attempts(1, accum.To(compile, "orient wave accumulate failed: compile partial dossier")).
		OnClass(wf.Blocked, accum.To(compile, "orient wave accumulate blocked: compile partial dossier")).
		OnClass(wf.Unavailable, accum.To(compile, "orient wave accumulate unavailable: compile partial dossier")))

	// 5. OrientSynthesize
	wf.MaxVisits(wf.Const(maxOrientVisits), synthesize.To(compile, "orient synthesize visit limit reached: compile partial dossier"))
	synthesize.Spec(
		tieredPromptTemplate(
			stateOf(d, "OrientSynthesize"),
			assets.File("super-code/orient-prompt.tmpl.md"),
			wf.Untrusted("GOAL", goalP),
			wf.OptionalInput(wf.Untrusted("NFR", nfrP)),
			wf.BoundPath("WORKSPACE", "{integrationWorktree}"),
			wf.Label("ORIENT_DEPTH", wf.OutField(preflight, "orientDepth")),
			wf.As("WAVE_NUM", wf.OutField(accum, "waveNum")),
			wf.As("MAX_WAVES", wf.OutField(accum, "maxWaves")),
			wf.As("ITEM_CAP", wf.OutField(accum, "itemCap")),
			wf.As("REMAINING_SPIKES", wf.OutField(accum, "remainingSpikes")),
			wf.BoundPath("ORIENT_LEDGER_PATH", inRecords(OrientLedgerPath)),
			wf.LastRefusal(),
		).Section("synthesize"),
		wf.Attempts(2, synthesize.To(compile, "orient synthesize exhausted: compile partial dossier")).
			OnClass(wf.Blocked, synthesize.To(compile, "orient synthesize blocked: compile partial dossier")).
			OnClass(wf.Unavailable, synthesize.To(compile, "orient synthesize unavailable: compile partial dossier")),
		orientSynthesizeCheck(preflight, accum),
	)
	synContinue := synthesize.To(prepWave, "continue deep orientation discovery").With(orientWaves.Inc())
	synDone := synthesize.To(compile, "orientation synthesis complete").With(orientSynthDone.Inc())
	synthesize.Route(func(o OrientSynthesizeOut, c wf.Ctx) wf.Edge[OrientSynthesize] {
		pf := wf.ComputedOf(c, preflight)
		a := wf.ComputedOf(c, accum)
		if strings.TrimSpace(o.Action) == "continue" && pf.OrientDepth == string(DepthDeep) && a.WaveNum < pf.OrientMaxWaves {
			return synContinue
		}
		return synDone
	}, synContinue, synDone)

	// 6. OrientCompile
	cWrite := compile.To(design, "orientation dossier written").With(dossierEffects("orient")...)
	cEmpty := compile.To(design, "orientation dossier empty")
	compile.Route(func(o researchDossierOut, _ wf.Ctx) wf.Edge[OrientCompile] {
		if o.HasContent {
			return cWrite
		}
		return cEmpty
	}, cWrite, cEmpty)
	compile.Retry(wf.Attempts(1, compile.To(design, "orientation dossier failed: design without orientation")).
		OnClass(wf.Blocked, compile.To(design, "orientation dossier blocked: design without orientation")).
		OnClass(wf.Unavailable, compile.To(design, "orientation dossier unavailable: design without orientation")))

	return orientStages{scope: scope, compile: compile}
}
