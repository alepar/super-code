package superauto

import (
	"strings"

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
		Mode        RoastMode `json:"mode"`
		Target      string    `json:"target"`
		SpecPath    string    `json:"specPath,omitempty"`
		Worktree    string    `json:"worktree,omitempty"`
		Base        string    `json:"base"`
		Profile     string    `json:"profile,omitempty"`
		Cap         int       `json:"cap"`
		SkipJudging bool      `json:"skipJudging,omitempty"`
		SingleJudge bool      `json:"singleJudge,omitempty"`
		SingleScout bool      `json:"singleScout,omitempty"`
		MinSeverity string    `json:"minSeverity,omitempty"`
		NFR         string    `json:"nfr,omitempty"`
	}
)

// SuperCode is the supercode entry: vision/idea to polished, verified product.
func SuperCode() *wf.Def {
	return buildDevelopmentDef(EntrySuperCode, describeDevelopment, false)
}

// SuperRoast is the standalone superroast entry.
func SuperRoast() *wf.Def {
	type (
		Preflight struct{}
		RoastRun  struct{}
		Done      struct{}
		StopHard  struct{}
	)

	d := wf.New(EntrySuperRoast).Version(2).Assets(buildAssets()).Describe(describeRoast)
	d.OnFailureAs(wf.Uncertain, wf.Blocked)

	opts := wf.Options[Options](d)
	modeP := d.Param("mode")
	targetP := d.Param("target")
	worktreeP := d.Param("worktree")
	profileP := d.Param("profile")
	judgeCapP := d.Param(JudgeCapParam)
	depthP := d.Param(DepthParam)
	minSevP := d.Param(MinSeverityParam)
	nfrP := d.Param(NFRParam)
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

	roastChild := Roast()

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
		return roastPre{
			Mode:        m,
			Target:      t,
			SpecPath:    specPath,
			Worktree:    wt,
			Base:        c.Param(baseP),
			Profile:     strings.TrimSpace(c.Param(profileP)),
			Cap:         judgeCapValue(c.Param(judgeCapP)),
			SkipJudging: dCfg.SkipJudging,
			SingleJudge: dCfg.SingleJudge,
			SingleScout: dCfg.SingleScout,
			MinSeverity: minSeverityValue(c.Param(minSevP)),
			NFR:         strings.TrimSpace(c.Param(nfrP)),
		}, nil
	})

	roastRun := wf.NewSub[RoastRun](d, roastChild, func(c wf.Ctx) RoastInput {
		p := wf.ComputedOf(c, pre)
		return RoastInput{
			SinglePass:  true,
			SkipJudging: p.SkipJudging,
			SingleJudge: p.SingleJudge,
			SingleScout: p.SingleScout,
			Mode:        p.Mode,
			SpecPath:    p.SpecPath,
			Worktree:    p.Worktree,
			Base:        p.Base,
			Target:      p.Target,
			Iteration:   1,
			RoundCap:    1,
			Cap:         p.Cap,
			MinSeverity: p.MinSeverity,
			Profile:     p.Profile,
			NFR:         p.NFR,
			Options:     wf.OptionsOf(c, opts),
		}
	}).Labels("roast")

	done := wf.NewTerminal[Done](d, wf.Success)
	done.PartialWhen(func(c wf.Ctx) bool {
		return wf.ChildResult(c, roastRun).Verdict == Degraded
	})
	stopHard := wf.NewTerminal[StopHard](d, wf.Stopped)

	pre.ThenTo(roastRun, "start standalone roast")
	pre.Retry(wf.Attempts(1, pre.To(stopHard, "preflight failed").Ends(endsBadInput)))
	roastRun.Exits(
		wf.OnExit[RoastConverged](roastRun.To(done, "roast converged")),
		wf.OnExit[RoastNotConverged](roastRun.To(done, "roast not converged")),
		wf.OnExit[RoastCapped](roastRun.To(done, "roast capped")),
		wf.OnExit[RoastDegraded](roastRun.To(done, "roast degraded")),
	)

	return d
}
