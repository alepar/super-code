package superauto

import (
	"slices"

	"github.com/alepar/super/wf"
)

func inWorktree(p string) string { return wf.PathTemplate("{integrationWorktree}/" + p) }

func inRecords(p string) string { return wf.PathTemplate("{records}/" + p) }

func effectRecordPath(p string) wf.Text { return wf.PathText("{records}/" + p) }

func tieredPromptTemplate(state string, file wf.AssetFile, inputs ...wf.Input) wf.Prompt {
	return wf.PromptTemplate(file, withTypedScratch(state, inputs)...)
}

func tieredPromptTemplateFor[I any](state string, sel func(item I) string, file wf.AssetFile, sections []string, inputs ...wf.Input) wf.Prompt {
	return wf.PromptTemplateFor(sel, file, sections, withTypedScratch(state, inputs)...)
}

func stateOf(d *wf.Def, state string) string { return d.Name() + "-" + state }

func taskState(d *wf.Def, state string) string { return stateOf(d, state) + "-{taskId}" }

func withTypedScratch(_ string, inputs []wf.Input) []wf.Input {
	return append(slices.Clone(inputs), wf.BoundPath("SCRATCH", "{scratch}"))
}
