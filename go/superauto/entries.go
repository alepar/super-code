package superauto

import (
	"strings"

	supercode "github.com/alepar/super-code"
	"github.com/alepar/super/wf"
)

const (
	EntrySuperCode  = "supercode"
	EntrySuperRoast = "superroast"
)

const RoastDefaultCap = 3

type (
	EntryInput  struct{}
	EntryResult struct {
		EpicID         string `json:"epicId" pattern:"^[A-Za-z0-9][A-Za-z0-9._:-]*$"`
		RootAcceptance string `json:"rootAcceptance,omitempty"`
	}
	roastPre struct {
		Mode         RoastMode `json:"mode"`
		Target       string    `json:"target"`
		SpecPath     string    `json:"specPath,omitempty"`
		Worktree     string    `json:"worktree,omitempty"`
		Base         string    `json:"base"`
		Profile      string    `json:"profile,omitempty"`
		Goal         string    `json:"goal,omitempty"`
		Cap          int       `json:"cap"`
		SkipJudging  bool      `json:"skipJudging,omitempty"`
		SingleJudge  bool      `json:"singleJudge,omitempty"`
		UseMCP       bool      `json:"useMcp,omitempty"`
		MinSeverity  string    `json:"minSeverity,omitempty"`
		NFR          string    `json:"nfr,omitempty"`
		ResearchMode string    `json:"researchMode,omitempty"`
		SpikeCap     int       `json:"spikeCap,omitempty"`
	}
)

// SuperCode is the supercode entry: vision/idea to polished, verified product.
func SuperCode() *wf.Def {
	return buildDevelopmentDef(EntrySuperCode, describeDevelopment, false)
}

// SuperRoast is the standalone superroast entry.
func SuperRoast() *wf.Def {
	type (
		Preflight      struct{}
		RoastRun       struct{}
		RoastRunMCP    struct{}
		RoastRunDesign struct{}
		Done           struct{}
		StopHard       struct{}
	)

	d := wf.New(EntrySuperRoast).Version(2).Describe(describeRoast)
	assets := d.Assets(supercode.AssetsFS, "skills")
	d.OnFailureAs(wf.Uncertain, wf.Blocked)

	opts := wf.Options[Options](d)
	modeP := d.Param("mode")
	targetP := d.Param("target")
	worktreeP := d.Param("worktree")
	profileP := d.Param("profile")
	goalP := d.Param("goal")
	judgeCapP := d.Param(JudgeCapParam)
	depthP := d.Param(DepthParam)
	minSevP := d.Param(MinSeverityParam)
	nfrP := d.Param(NFRParam)
	designResearchP := d.Param(DesignResearchParam)
	spikeCapP := d.Param(SpikeCapParam)
	slugP := d.Param("slug")
	runTagP := d.Param("runTag")
	repoP := d.Param("repo")
	baseP := d.Param("base")
	toolsP := d.Param("tools")
	networkP := d.Param("network")
	cacheP := d.Param("toolchainCache")
	coordP := d.Param(CoordinatorParam)
	coordSrcP := d.Param(CoordinatorSourceParam)
	handoffP := d.Param(HandoffParam)
	d.RunKey(slugP)

	roastMCP := roastWithMCPChild(assets, true)
	roastNoMCP := roastWithMCPChild(assets, false)

	pre := wf.NewCompute[Preflight](d, func(c wf.Ctx) (roastPre, error) {
		_ = c.Param(runTagP)
		_ = c.Param(repoP)
		_ = c.Param(toolsP)
		_ = c.Param(networkP)
		_ = c.Param(cacheP)
		_ = c.Param(coordP)
		_ = c.Param(coordSrcP)
		_ = c.Param(handoffP)
		m := RoastMode(c.Param(modeP))
		t := c.Param(targetP)
		var specPath string
		if m == ModeDesign {
			specPath = strings.TrimPrefix(t, "./")
		}
		wt := strings.TrimSpace(c.Param(worktreeP))
		if wt == "" {
			wt = "."
		}
		dCfg := depthValue(c.Param(depthP))
		goal := strings.TrimSpace(c.Param(goalP))
		rawDR := strings.TrimSpace(c.Param(designResearchP))
		var researchMode string
		var spikeCap int
		if rawDR != "" {
			if _, err := ParseResearchMode(rawDR); err != nil {
				return roastPre{}, err
			}
		}
		sc, err := parseCap(SpikeCapParam, c.Param(spikeCapP), DefaultSpikeCap, maxSpikeCap)
		if err != nil {
			return roastPre{}, err
		}
		if m == ModeDesign && !dCfg.SkipJudging {
			if rawDR == "" {
				rawDR = "on"
			}
			rm, _ := ParseResearchMode(rawDR)
			if rm != ResearchModeOff {
				researchMode = rm.roastResearchMode()
				spikeCap = sc
			}
		}
		return roastPre{
			Mode:         m,
			Target:       t,
			SpecPath:     specPath,
			Worktree:     wt,
			Base:         c.Param(baseP),
			Profile:      strings.TrimSpace(c.Param(profileP)),
			Goal:         goal,
			Cap:          judgeCapValue(c.Param(judgeCapP)),
			SkipJudging:  dCfg.SkipJudging,
			SingleJudge:  dCfg.SingleJudge,
			UseMCP:       dCfg.Depth == DepthDeep,
			MinSeverity:  minSeverityValue(c.Param(minSevP)),
			NFR:          strings.TrimSpace(c.Param(nfrP)),
			ResearchMode: researchMode,
			SpikeCap:     spikeCap,
		}, nil
	})

	roastInput := func(c wf.Ctx) RoastInput {
		p := wf.ComputedOf(c, pre)
		return RoastInput{
			SinglePass:   true,
			SkipJudging:  p.SkipJudging,
			SingleJudge:  p.SingleJudge,
			Mode:         p.Mode,
			SpecPath:     p.SpecPath,
			Worktree:     p.Worktree,
			Base:         p.Base,
			Target:       p.Target,
			Iteration:    1,
			RoundCap:     1,
			Cap:          p.Cap,
			MinSeverity:  p.MinSeverity,
			Profile:      p.Profile,
			Goal:         p.Goal,
			NFR:          p.NFR,
			ResearchMode: p.ResearchMode,
			SpikeCap:     p.SpikeCap,
			Options:      wf.OptionsOf(c, opts),
		}
	}

	roastRun := wf.NewSub[RoastRun](d, roastNoMCP, roastInput)
	roastRunMCP := wf.NewSub[RoastRunMCP](d, roastMCP, roastInput)
	roastRunDesign := wf.NewSub[RoastRunDesign](d, designModeRoastChild(assets), roastInput)

	done := wf.NewTerminal[Done](d, wf.Success)
	done.PartialWhen(func(c wf.Ctx) bool {
		switch p := wf.ComputedOf(c, pre); {
		case p.Mode == ModeDesign:
			return wf.ChildResult(c, roastRunDesign).Verdict == Degraded
		case p.UseMCP:
			return wf.ChildResult(c, roastRunMCP).Verdict == Degraded
		default:
			return wf.ChildResult(c, roastRun).Verdict == Degraded
		}
	})
	stopHard := wf.NewTerminal[StopHard](d, wf.Stopped)

	preToNoMCP := pre.To(roastRun, "start standalone roast")
	preToMCP := pre.To(roastRunMCP, "start standalone roast (mcp)")
	preToDesign := pre.To(roastRunDesign, "start standalone design roast")
	pre.Route(func(p roastPre, _ wf.Ctx) wf.Edge[Preflight] {
		switch {
		case p.Mode == ModeDesign:
			return preToDesign
		case p.UseMCP:
			return preToMCP
		default:
			return preToNoMCP
		}
	}, preToNoMCP, preToMCP, preToDesign)
	pre.Retry(wf.Attempts(1, pre.To(stopHard, "preflight failed").Ends(endsBadInput)))
	roastRun.Exits(
		wf.OnExit[RoastConverged](roastRun.To(done, "roast converged")),
		wf.OnExit[RoastNotConverged](roastRun.To(done, "roast not converged")),
		wf.OnExit[RoastCapped](roastRun.To(done, "roast capped")),
		wf.OnExit[RoastDegraded](roastRun.To(done, "roast degraded")),
	)
	roastRunMCP.Exits(
		wf.OnExit[RoastConverged](roastRunMCP.To(done, "roast converged")),
		wf.OnExit[RoastNotConverged](roastRunMCP.To(done, "roast not converged")),
		wf.OnExit[RoastCapped](roastRunMCP.To(done, "roast capped")),
		wf.OnExit[RoastDegraded](roastRunMCP.To(done, "roast degraded")),
	)
	roastRunDesign.Exits(
		wf.OnExit[RoastConverged](roastRunDesign.To(done, "roast converged")),
		wf.OnExit[RoastNotConverged](roastRunDesign.To(done, "roast not converged")),
		wf.OnExit[RoastCapped](roastRunDesign.To(done, "roast capped")),
		wf.OnExit[RoastDegraded](roastRunDesign.To(done, "roast degraded")),
	)

	return d
}
