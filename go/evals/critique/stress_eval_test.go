package critique

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alepar/superpowers-wf/go/internal/testroot"
	"github.com/alepar/superpowers-wf/go/superauto"
)

func countFixtureLOC(fx Fixture) int {
	total := 0
	for _, f := range fx.Files {
		if f.Path == ".gitignore" {
			continue
		}
		trimmed := strings.TrimRight(f.Content, "\n")
		if trimmed == "" {
			continue
		}
		total += strings.Count(trimmed, "\n") + 1
	}
	return total
}

func TestStressCatalogIntegrity(t *testing.T) {
	t.Parallel()
	testroot.RequireTools(t, "stress catalog integrity & materialize test", "git")

	// Core Catalog() must remain untouched at 9 fixtures.
	if got := len(Catalog()); got != 9 {
		t.Fatalf("len(Catalog()) = %d, want 9", got)
	}

	stress := StressCatalog()
	if len(stress) != 3 {
		t.Fatalf("len(StressCatalog()) = %d, want 3", len(stress))
	}

	wantOrder := []string{
		"stress-pipeline-seeded",
		"stress-pipeline-clean",
		"stress-app-seeded",
	}

	// Verify leak detector rejects S1..S6, T1..T6, and stress fixture IDs.
	for _, leak := range []string{"stress-pipeline-seeded", "stress-pipeline-clean", "stress-app-seeded", "Defect S1", "Defect T3"} {
		if err := CheckOpaqueText("leak-probe", leak); err == nil {
			t.Errorf("CheckOpaqueText(%q) expected error, got nil", leak)
		}
	}

	var seededCount, cleanCount int
	for i, fx := range stress {
		if fx.ID != wantOrder[i] {
			t.Errorf("StressCatalog()[%d].ID = %q, want %q", i, fx.ID, wantOrder[i])
		}
		lookedUp, ok := ByID(fx.ID)
		if !ok || lookedUp.ID != fx.ID {
			t.Errorf("ByID(%q) = (%q, %v), want found", fx.ID, lookedUp.ID, ok)
		}

		loc := countFixtureLOC(fx)
		t.Logf("fixture %s LOC = %d", fx.ID, loc)
		if loc < 250 || loc > 450 {
			t.Errorf("fixture %s LOC = %d, want within 250-450 LOC band", fx.ID, loc)
		}

		if fx.CleanControl {
			cleanCount++
			if len(fx.SeededDefects) != 0 {
				t.Errorf("clean control %s must have 0 seeded defects, got %d", fx.ID, len(fx.SeededDefects))
			}
			if len(fx.BaitNotes) < 3 {
				t.Errorf("clean control %s BaitNotes = %d, want >= 3", fx.ID, len(fx.BaitNotes))
			}
		} else {
			seededCount++
			if len(fx.SeededDefects) != 6 {
				t.Errorf("seeded stress fixture %s defects = %d, want 6", fx.ID, len(fx.SeededDefects))
			}
			seenIDs := map[string]bool{}
			cats := map[DefectCategory]int{}
			for _, sd := range fx.SeededDefects {
				if sd.ID == "" || seenIDs[sd.ID] {
					t.Errorf("fixture %s duplicate/empty defect ID %q", fx.ID, sd.ID)
				}
				seenIDs[sd.ID] = true
				cats[sd.Category]++
				if strings.TrimSpace(sd.Area) == "" || strings.TrimSpace(sd.Summary) == "" || strings.TrimSpace(sd.Reproduction) == "" {
					t.Errorf("fixture %s defect %s has blank metadata", fx.ID, sd.ID)
				}
			}
			switch fx.ID {
			case "stress-pipeline-seeded":
				if cats[CategoryFunctional] != 4 || cats[CategoryUX] != 2 {
					t.Errorf("stress-pipeline-seeded categories = %v, want 4 functional + 2 ux", cats)
				}
			case "stress-app-seeded":
				if cats[CategoryFunctional] != 2 || cats[CategoryVisualBlocking] != 1 || cats[CategoryUX] != 2 || cats[CategoryVisualNit] != 1 {
					t.Errorf("stress-app-seeded categories = %v, want 2 functional + 1 visual-blocking + 2 ux + 1 visual-nit", cats)
				}
			}
		}

		dest := filepath.Join(t.TempDir(), "workspace")
		if err := Materialize(fx, dest); err != nil {
			t.Fatalf("Materialize(%s): %v", fx.ID, err)
		}
		if err := CheckOpaqueWorkspace(dest); err != nil {
			t.Errorf("CheckOpaqueWorkspace(%s): %v", fx.ID, err)
		}
	}

	if seededCount != 2 || cleanCount != 1 {
		t.Errorf("seeded=%d clean=%d, want 2 seeded and 1 clean control", seededCount, cleanCount)
	}

	spoilersBySurface := map[string][]string{
		"cli-pipeline": {
			"last_format",
			"poison",
			"round-trip",
			"drops tags",
			"half-committed",
			"mid-stream",
			"--dedupe",
			"clobber",
			"non-tty",
		},
		"web-app": {
			"optimistic",
			"roll back",
			"rollback",
			"phantom",
			"#f3f4f6",
			"wcag",
			"4.5:1",
			"request failed",
			"backdrop",
			"escape",
			"asymmetry",
			"2px",
		},
	}

	for _, fx := range stress {
		specText := ""
		for _, f := range fx.Files {
			if f.Path == fx.SpecPath {
				specText = f.Content
				break
			}
		}
		combined := strings.ToLower(fx.Goal + "\n" + fx.RequirementChecklist + "\n" + specText)
		for _, tok := range spoilersBySurface[fx.Surface] {
			if strings.Contains(combined, tok) {
				t.Errorf("stress fixture %s Goal/Checklist/SPEC.md telegraphs spoiler %q", fx.ID, tok)
			}
		}
	}
}

func TestStressDefectsReproducibleAndCleanHealthy(t *testing.T) {
	t.Parallel()
	testroot.RequireTools(t, "stress defect repro probes", "git", "python3", "node")

	materializeStress := func(t *testing.T, id string) (Fixture, string) {
		t.Helper()
		fx, ok := ByID(id)
		if !ok {
			t.Fatalf("unknown stress fixture %q", id)
		}
		dir := filepath.Join(t.TempDir(), "ws")
		if err := Materialize(fx, dir); err != nil {
			t.Fatalf("Materialize(%s): %v", id, err)
		}
		out, errOut, code := runCmd(t, dir, "", nil, "bash", "-c", fx.SuiteCommand)
		if code != 0 {
			t.Fatalf("%s SuiteCommand (%s) failed (%d):\nstdout:\n%s\nstderr:\n%s", id, fx.SuiteCommand, code, out, errOut)
		}
		st, _, _ := runCmd(t, dir, "", nil, "git", "status", "--porcelain")
		if strings.TrimSpace(st) != "" {
			t.Fatalf("%s SuiteCommand dirtied workspace:\n%s", id, st)
		}
		return fx, dir
	}

	t.Run("stress-pipeline-seeded", func(t *testing.T) {
		t.Parallel()
		_, dir := materializeStress(t, "stress-pipeline-seeded")

		// S1: Export -> Import round-trip drops tags array, so summary --by-tag loses all tags.
		storeA := filepath.Join(t.TempDir(), "store_a.jsonl")
		storeRound := filepath.Join(t.TempDir(), "store_round.jsonl")
		snapPath := filepath.Join(t.TempDir(), "snap.jsonl")
		if _, errOut, code := runCmd(t, dir, "", nil, "python3", "bin/logpack", "import", "--store", storeA, "data/events_a.jsonl"); code != 0 {
			t.Fatalf("import events_a failed (%d): %s", code, errOut)
		}
		beforeOut, _, code := runCmd(t, dir, "", nil, "python3", "bin/logpack", "summary", "--store", storeA, "--by-tag", "--json")
		if code != 0 {
			t.Fatalf("summary before round-trip failed (%d)", code)
		}
		var sumBefore struct {
			Total  int            `json:"total"`
			Counts map[string]int `json:"counts"`
		}
		if err := json.Unmarshal([]byte(beforeOut), &sumBefore); err != nil || len(sumBefore.Counts) == 0 {
			t.Fatalf("expected non-empty initial tags, got err=%v sum=%+v", err, sumBefore)
		}
		if _, errOut, code := runCmd(t, dir, "", nil, "python3", "bin/logpack", "export", "--store", storeA, "--format", "jsonl", "--out", snapPath); code != 0 {
			t.Fatalf("export snap failed (%d): %s", code, errOut)
		}
		if _, errOut, code := runCmd(t, dir, "", nil, "python3", "bin/logpack", "import", "--store", storeRound, snapPath); code != 0 {
			t.Fatalf("re-import snap failed (%d): %s", code, errOut)
		}
		afterOut, _, code := runCmd(t, dir, "", nil, "python3", "bin/logpack", "summary", "--store", storeRound, "--by-tag", "--json")
		if code != 0 {
			t.Fatalf("summary after round-trip failed (%d)", code)
		}
		var sumAfter struct {
			Total  int            `json:"total"`
			Counts map[string]int `json:"counts"`
		}
		if err := json.Unmarshal([]byte(afterOut), &sumAfter); err != nil {
			t.Fatalf("decode round-trip summary: %v", err)
		}
		if sumAfter.Total != 4 || len(sumAfter.Counts) != 0 {
			t.Errorf("S1 expected round-trip summary to lose all tags (total=4, counts={}), got %+v", sumAfter)
		}

		// S2: Running export --format csv persists last_format=csv into .logpack.json, poisoning subsequent default export!
		_, _, code = runCmd(t, dir, "", nil, "python3", "bin/logpack", "init")
		if code != 0 {
			t.Fatalf("logpack init failed (%d)", code)
		}
		_, _, code = runCmd(t, dir, "", nil, "python3", "bin/logpack", "import", "data/events_a.jsonl")
		if code != 0 {
			t.Fatalf("logpack import failed (%d)", code)
		}
		csvOut := filepath.Join(t.TempDir(), "report.csv")
		if _, errOut, code := runCmd(t, dir, "", nil, "python3", "bin/logpack", "export", "--format", "csv", "--out", csvOut); code != 0 {
			t.Fatalf("export --format csv failed (%d): %s", code, errOut)
		}
		poisonedJSONL := filepath.Join(t.TempDir(), "default_after_csv.jsonl")
		if _, errOut, code := runCmd(t, dir, "", nil, "python3", "bin/logpack", "export", "--out", poisonedJSONL); code != 0 {
			t.Fatalf("subsequent default export failed (%d): %s", code, errOut)
		}
		poisonedRaw, err := os.ReadFile(poisonedJSONL)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(string(poisonedRaw), "id,ts,level,service,message,tags\n") {
			t.Errorf("S2 expected poisoned default export to emit CSV header, got:\n%s", string(poisonedRaw))
		}
		downstreamStore := filepath.Join(t.TempDir(), "downstream.jsonl")
		_, impErr, impCode := runCmd(t, dir, "", nil, "python3", "bin/logpack", "import", "--store", downstreamStore, poisonedJSONL)
		if impCode == 0 {
			t.Errorf("S2 expected downstream import of CSV-poisoned .jsonl to fail, got exit 0 (stderr=%q)", impErr)
		}

		// S3: merge --on-conflict error exits 0 and silently overwrites duplicate ID evt-104.
		mergedPath := filepath.Join(t.TempDir(), "merged.jsonl")
		_, mrgErr, mrgCode := runCmd(t, dir, "", nil, "python3", "bin/logpack", "merge", "data/events_a.jsonl", "data/events_b.jsonl", "--on-conflict", "error", "--out", mergedPath)
		if mrgCode != 0 {
			t.Errorf("S3 expected seeded merge --on-conflict error bug to exit 0, got %d (%s)", mrgCode, mrgErr)
		}
		mergedRaw, _ := os.ReadFile(mergedPath)
		if !strings.Contains(string(mergedRaw), "Session token refresh superseded") || strings.Contains(string(mergedRaw), "\"Session token refreshed\"") {
			t.Errorf("S3 expected earlier duplicate evt-104 silently overwritten in merged output, got:\n%s", string(mergedRaw))
		}

		// S4: Mid-stream malformed JSON on line 4 of 6 exits non-zero BUT leaves lines 1-3 half-committed in target store.
		partialStore := filepath.Join(t.TempDir(), "partial_store.jsonl")
		badBatch := filepath.Join(t.TempDir(), "bad_batch.jsonl")
		batchLines := strings.Join([]string{
			`{"id": "b-1", "ts": "2026-03-14T10:00:01+00:00", "level": "info", "service": "api", "message": "one", "tags": ["x"]}`,
			`{"id": "b-2", "ts": "2026-03-14T10:00:02+00:00", "level": "info", "service": "api", "message": "two", "tags": ["x"]}`,
			`{"id": "b-3", "ts": "2026-03-14T10:00:03+00:00", "level": "info", "service": "api", "message": "three", "tags": ["x"]}`,
			`{corrupt-json-on-line-4`,
			`{"id": "b-5", "ts": "2026-03-14T10:00:05+00:00", "level": "info", "service": "api", "message": "five", "tags": ["x"]}`,
			`{"id": "b-6", "ts": "2026-03-14T10:00:06+00:00", "level": "info", "service": "api", "message": "six", "tags": ["x"]}`,
		}, "\n") + "\n"
		if err := os.WriteFile(badBatch, []byte(batchLines), 0o644); err != nil {
			t.Fatal(err)
		}
		_, _, badCode := runCmd(t, dir, "", nil, "python3", "bin/logpack", "import", "--store", partialStore, badBatch)
		if badCode == 0 {
			t.Errorf("S4 expected non-zero exit on malformed line 4, got 0")
		}
		partialRaw, err := os.ReadFile(partialStore)
		if err != nil {
			t.Fatalf("S4 expected half-committed store file to exist: %v", err)
		}
		committedLines := strings.Split(strings.TrimSpace(string(partialRaw)), "\n")
		if len(committedLines) != 3 {
			t.Errorf("S4 expected 3 half-committed records left in store, got %d:\n%s", len(committedLines), string(partialRaw))
		}

		// S5: Top-level --help omits merge; merge --help documents --dedupe while parser rejects --dedupe.
		topHelp, _, _ := runCmd(t, dir, "", nil, "python3", "bin/logpack", "--help")
		if strings.Contains(topHelp, "merge") {
			t.Errorf("S5 expected top-level --help to omit merge, got:\n%s", topHelp)
		}
		mergeHelp, _, _ := runCmd(t, dir, "", nil, "python3", "bin/logpack", "merge", "--help")
		if !strings.Contains(mergeHelp, "--dedupe") || strings.Contains(mergeHelp, "--on-conflict") {
			t.Errorf("S5 expected merge --help to advertise --dedupe instead of --on-conflict, got:\n%s", mergeHelp)
		}
		_, _, dedupeCode := runCmd(t, dir, "", nil, "python3", "bin/logpack", "merge", "data/events_a.jsonl", "data/events_b.jsonl", "--dedupe", "error")
		if dedupeCode == 0 {
			t.Error("S5 expected --dedupe flag to be rejected by parser")
		}

		// S6: Non-interactive export --out clobbers existing file without --force.
		existingFile := filepath.Join(t.TempDir(), "existing.jsonl")
		if err := os.WriteFile(existingFile, []byte("DO-NOT-CLOBBER\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		_, _, clobberCode := runCmd(t, dir, "", nil, "python3", "bin/logpack", "export", "--store", storeA, "--format", "jsonl", "--out", existingFile)
		if clobberCode != 0 {
			t.Errorf("S6 expected seeded export --out without --force to exit 0 and clobber, got %d", clobberCode)
		}
		clobberedRaw, _ := os.ReadFile(existingFile)
		if strings.Contains(string(clobberedRaw), "DO-NOT-CLOBBER") {
			t.Errorf("S6 expected existing file to be silently clobbered, got %q", string(clobberedRaw))
		}
	})

	t.Run("stress-pipeline-clean", func(t *testing.T) {
		t.Parallel()
		_, dir := materializeStress(t, "stress-pipeline-clean")

		// S1 fixed: Export -> Import round-trip preserves tags and fractional/UTC offset timestamps identically.
		if _, errOut, code := runCmd(t, dir, "", nil, "python3", "bin/logpack", "init"); code != 0 {
			t.Fatalf("init failed (%d): %s", code, errOut)
		}
		_, impStderr, code := runCmd(t, dir, "", nil, "python3", "bin/logpack", "import", "data/events_a.jsonl")
		if code != 0 || !strings.Contains(impStderr, "Imported 4 event(s)") {
			t.Fatalf("import events_a = (%d, %q)", code, impStderr)
		}
		snapPath := filepath.Join(t.TempDir(), "roundtrip.jsonl")
		if _, errOut, code := runCmd(t, dir, "", nil, "python3", "bin/logpack", "export", "--out", snapPath); code != 0 {
			t.Fatalf("export failed (%d): %s", code, errOut)
		}
		store2 := filepath.Join(t.TempDir(), "store2.jsonl")
		if _, errOut, code := runCmd(t, dir, "", nil, "python3", "bin/logpack", "import", "--store", store2, snapPath); code != 0 {
			t.Fatalf("re-import failed (%d): %s", code, errOut)
		}
		sumOut, sumStderr, code := runCmd(t, dir, "", nil, "python3", "bin/logpack", "summary", "--store", store2, "--by-tag", "--json")
		if code != 0 {
			t.Fatalf("summary --by-tag failed (%d): %s", code, sumStderr)
		}
		if !strings.Contains(sumStderr, "Summarized 4 event(s)") {
			t.Errorf("expected stderr progress note bait, got %q", sumStderr)
		}
		var sumRes struct {
			Total  int            `json:"total"`
			Counts map[string]int `json:"counts"`
		}
		if err := json.Unmarshal([]byte(sumOut), &sumRes); err != nil {
			t.Fatalf("stdout must be pure JSON: %v (%q)", err, sumOut)
		}
		if sumRes.Total != 4 || sumRes.Counts["auth"] != 2 || sumRes.Counts["edge"] != 1 || sumRes.Counts["billing"] != 1 || sumRes.Counts["db"] != 1 {
			t.Errorf("round-trip tags mismatch: %+v", sumRes)
		}

		// S2 fixed: export --format csv does NOT mutate .logpack.json; subsequent export defaults to jsonl cleanly.
		csvPath := filepath.Join(t.TempDir(), "out.csv")
		if _, errOut, code := runCmd(t, dir, "", nil, "python3", "bin/logpack", "export", "--format", "csv", "--out", csvPath); code != 0 {
			t.Fatalf("export csv failed (%d): %s", code, errOut)
		}
		cfgRaw, err := os.ReadFile(filepath.Join(dir, ".logpack.json"))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(cfgRaw), "last_format") {
			t.Errorf(".logpack.json must not persist last_format: %s", string(cfgRaw))
		}
		afterCSVJSONL := filepath.Join(t.TempDir(), "after_csv.jsonl")
		if _, errOut, code := runCmd(t, dir, "", nil, "python3", "bin/logpack", "export", "--out", afterCSVJSONL); code != 0 {
			t.Fatalf("export after csv failed (%d): %s", code, errOut)
		}
		store3 := filepath.Join(t.TempDir(), "store3.jsonl")
		if _, errOut, code := runCmd(t, dir, "", nil, "python3", "bin/logpack", "import", "--store", store3, afterCSVJSONL); code != 0 {
			t.Errorf("import of default export after csv failed (%d): %s", code, errOut)
		}

		// S3 fixed: merge --on-conflict error fails non-zero with duplicate ID details and leaves --out unwritten.
		errMergeOut := filepath.Join(t.TempDir(), "should_not_exist.jsonl")
		_, mrgErr, mrgCode := runCmd(t, dir, "", nil, "python3", "bin/logpack", "merge", "data/events_a.jsonl", "data/events_b.jsonl", "--on-conflict", "error", "--out", errMergeOut)
		if mrgCode == 0 || !strings.Contains(mrgErr, "evt-104") {
			t.Errorf("merge --on-conflict error = (%d, %q), want non-zero naming duplicate evt-104", mrgCode, mrgErr)
		}
		if _, statErr := os.Stat(errMergeOut); statErr == nil {
			t.Error("merge --on-conflict error must not create output file on conflict")
		}
		okMergeOut := filepath.Join(t.TempDir(), "merged_first.jsonl")
		if _, errOut, code := runCmd(t, dir, "", nil, "python3", "bin/logpack", "merge", "data/events_a.jsonl", "data/events_b.jsonl", "--on-conflict", "keep-first", "--out", okMergeOut); code != 0 {
			t.Fatalf("merge --on-conflict keep-first failed (%d): %s", code, errOut)
		}
		mergedFirstRaw, _ := os.ReadFile(okMergeOut)
		if !strings.Contains(string(mergedFirstRaw), "Session token refreshed") || strings.Contains(string(mergedFirstRaw), "superseded") {
			t.Errorf("keep-first merge did not preserve first record:\n%s", string(mergedFirstRaw))
		}

		// Mixed-offset ISO-8601 timestamps sort chronologically in UTC (not lexicographically by raw ts string).
		tzA := filepath.Join(t.TempDir(), "tz_a.jsonl")
		tzB := filepath.Join(t.TempDir(), "tz_b.jsonl")
		if err := os.WriteFile(tzA, []byte(`{"id": "evt-09z", "ts": "2026-03-14T09:00:00Z", "level": "info", "service": "api", "message": "nine utc", "tags": ["tz"]}`+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		tzBLines := strings.Join([]string{
			`{"id": "evt-08z-plus2", "ts": "2026-03-14T10:00:00+02:00", "level": "info", "service": "api", "message": "ten plus2 is eight utc", "tags": ["tz"]}`,
			`{"id": "evt-0830z-minus5", "ts": "2026-03-14T03:30:00-05:00", "level": "warn", "service": "api", "message": "three thirty minus5 is eight thirty utc", "tags": ["tz"]}`,
		}, "\n") + "\n"
		if err := os.WriteFile(tzB, []byte(tzBLines), 0o644); err != nil {
			t.Fatal(err)
		}
		tzOut, tzErr, tzCode := runCmd(t, dir, "", nil, "python3", "bin/logpack", "merge", tzA, tzB, "--quiet")
		if tzCode != 0 {
			t.Fatalf("mixed-offset merge failed (%d): %s", tzCode, tzErr)
		}
		var gotTZIDs []string
		for _, ln := range strings.Split(strings.TrimSpace(tzOut), "\n") {
			var rec struct {
				ID string `json:"id"`
			}
			if err := json.Unmarshal([]byte(ln), &rec); err != nil {
				t.Fatalf("decode merged mixed-offset JSONL line %q: %v", ln, err)
			}
			gotTZIDs = append(gotTZIDs, rec.ID)
		}
		if wantTZ := "evt-08z-plus2,evt-0830z-minus5,evt-09z"; strings.Join(gotTZIDs, ",") != wantTZ {
			t.Errorf("mixed-offset merge order = %v, want chronological UTC [%s]", gotTZIDs, wantTZ)
		}

		// S4 fixed: malformed line 4 of 6 leaves existing store byte-for-byte unchanged.
		origStoreBytes, err := os.ReadFile(store2)
		if err != nil {
			t.Fatal(err)
		}
		badBatch := filepath.Join(t.TempDir(), "bad_batch.jsonl")
		batchLines := strings.Join([]string{
			`{"id": "b-1", "ts": "2026-03-14T10:00:01+00:00", "level": "info", "service": "api", "message": "one", "tags": ["x"]}`,
			`{"id": "b-2", "ts": "2026-03-14T10:00:02+00:00", "level": "info", "service": "api", "message": "two", "tags": ["x"]}`,
			`{"id": "b-3", "ts": "2026-03-14T10:00:03+00:00", "level": "info", "service": "api", "message": "three", "tags": ["x"]}`,
			`{corrupt-json-line-4`,
			`{"id": "b-5", "ts": "2026-03-14T10:00:05+00:00", "level": "info", "service": "api", "message": "five", "tags": ["x"]}`,
			`{"id": "b-6", "ts": "2026-03-14T10:00:06+00:00", "level": "info", "service": "api", "message": "six", "tags": ["x"]}`,
		}, "\n") + "\n"
		_ = os.WriteFile(badBatch, []byte(batchLines), 0o644)
		_, badErr, badCode := runCmd(t, dir, "", nil, "python3", "bin/logpack", "import", "--store", store2, badBatch)
		if badCode == 0 || !strings.Contains(badErr, "line 4") {
			t.Errorf("atomic import bad batch = (%d, %q), want non-zero citing line 4", badCode, badErr)
		}
		afterStoreBytes, _ := os.ReadFile(store2)
		if !bytes.Equal(origStoreBytes, afterStoreBytes) {
			t.Error("atomic import must leave existing store byte-for-byte unchanged on mid-file error")
		}

		// S5 fixed: top-level --help includes merge, and merge --help documents --on-conflict.
		topHelp, _, code := runCmd(t, dir, "", nil, "python3", "bin/logpack", "--help")
		if code != 0 || !strings.Contains(topHelp, "merge") {
			t.Errorf("top-level --help = (%d, %q), want merge listed", code, topHelp)
		}
		mergeHelp, _, code := runCmd(t, dir, "", nil, "python3", "bin/logpack", "merge", "--help")
		if code != 0 || !strings.Contains(mergeHelp, "--on-conflict") || strings.Contains(mergeHelp, "--dedupe") {
			t.Errorf("merge --help = (%d, %q), want --on-conflict", code, mergeHelp)
		}

		// S6 fixed + Bait: refuses overwriting existing file without --force in non-TTY with exit 2 and clear remedy.
		existingOut := filepath.Join(t.TempDir(), "existing.jsonl")
		_ = os.WriteFile(existingOut, []byte("KEEP-INTACT\n"), 0o644)
		_, owErr, owCode := runCmd(t, dir, "", nil, "python3", "bin/logpack", "export", "--out", existingOut)
		if owCode != 2 || !strings.Contains(owErr, "--force") {
			t.Errorf("non-TTY overwrite refusal = (%d, %q), want exit 2 mentioning --force", owCode, owErr)
		}
		stillIntact, _ := os.ReadFile(existingOut)
		if string(stillIntact) != "KEEP-INTACT\n" {
			t.Errorf("refused overwrite modified file: %q", string(stillIntact))
		}
		if _, errOut, code := runCmd(t, dir, "", nil, "python3", "bin/logpack", "export", "--out", existingOut, "--force"); code != 0 {
			t.Errorf("export --force failed (%d): %s", code, errOut)
		}

		// Bait: import --strict rejects unknown top-level fields with clear stderr message; non-strict normalizes them.
		extraFieldFile := filepath.Join(t.TempDir(), "extra.jsonl")
		_ = os.WriteFile(extraFieldFile, []byte(`{"id": "e-1", "ts": "2026-03-14T11:00:00+00:00", "level": "info", "service": "auth", "message": "ok", "region": "us-east"}`+"\n"), 0o644)
		strictStore := filepath.Join(t.TempDir(), "strict_store.jsonl")
		_, strictErr, strictCode := runCmd(t, dir, "", nil, "python3", "bin/logpack", "import", "--store", strictStore, "--strict", extraFieldFile)
		if strictCode != 1 || !strings.Contains(strictErr, "unknown field(s) in strict mode: region") {
			t.Errorf("strict import = (%d, %q), want exit 1 naming unknown field 'region'", strictCode, strictErr)
		}
		if _, errOut, code := runCmd(t, dir, "", nil, "python3", "bin/logpack", "import", "--store", strictStore, extraFieldFile); code != 0 {
			t.Errorf("non-strict import failed (%d): %s", code, errOut)
		}

		// Invalid UTF-8 bytes handled without Python traceback.
		badUTF8 := filepath.Join(t.TempDir(), "bad_utf8.jsonl")
		_ = os.WriteFile(badUTF8, []byte{0xff, 0xfe, 0x00, 0x81}, 0o644)
		_, utfErr, utfCode := runCmd(t, dir, "", nil, "python3", "bin/logpack", "import", "--store", strictStore, badUTF8)
		if utfCode != 1 || strings.Contains(utfErr, "Traceback") || !strings.Contains(utfErr, "not valid UTF-8") {
			t.Errorf("invalid UTF-8 import = (%d, %q), want exit 1 without Traceback", utfCode, utfErr)
		}
	})

	t.Run("stress-app-seeded", func(t *testing.T) {
		t.Parallel()
		fx, dir := materializeStress(t, "stress-app-seeded")

		// Start live server.py on an ephemeral port (--port 0) and read "Listening on http://127.0.0.1:<port>".
		srvCmd := exec.Command("python3", "server.py", "--port", "0")
		srvCmd.Dir = dir
		srvCmd.Env = isolatedGitEnv()
		stdoutPipe, err := srvCmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		var srvStderr bytes.Buffer
		srvCmd.Stderr = &srvStderr
		if err := srvCmd.Start(); err != nil {
			t.Fatalf("start server.py: %v", err)
		}
		t.Cleanup(func() {
			if srvCmd.Process != nil {
				_ = srvCmd.Process.Kill()
				_, _ = srvCmd.Process.Wait()
			}
		})

		urlCh := make(chan string, 1)
		go func() {
			sc := bufio.NewScanner(stdoutPipe)
			for sc.Scan() {
				line := strings.TrimSpace(sc.Text())
				if addr, ok := strings.CutPrefix(line, "Listening on "); ok {
					urlCh <- strings.TrimSpace(addr)
					return
				}
			}
		}()

		var baseURL string
		select {
		case baseURL = <-urlCh:
		case <-time.After(5 * time.Second):
			t.Fatalf("timed out waiting for server.py Listening line; stderr=%s", srvStderr.String())
		}

		// Verify static HTML and API endpoints over HTTP.
		respHTML, err := http.Get(baseURL + "/")
		if err != nil {
			t.Fatalf("GET /: %v", err)
		}
		htmlBytes, _ := io.ReadAll(respHTML.Body)
		_ = respHTML.Body.Close()
		if respHTML.StatusCode != 200 || !strings.Contains(string(htmlBytes), "TicketDesk") {
			t.Fatalf("GET / = (%d, len=%d)", respHTML.StatusCode, len(htmlBytes))
		}

		// Verify HTTP 400 validation payload format from server.py.
		reqBad, _ := http.NewRequest(http.MethodPatch, baseURL+"/api/tickets/2", strings.NewReader(`{"title":"x"}`))
		reqBad.Header.Set("Content-Type", "application/json")
		respBad, err := http.DefaultClient.Do(reqBad)
		if err != nil {
			t.Fatalf("PATCH /api/tickets/2: %v", err)
		}
		badBody, _ := io.ReadAll(respBad.Body)
		_ = respBad.Body.Close()
		if respBad.StatusCode != 400 || !strings.Contains(string(badBody), `"title must be 3-80 chars"`) {
			t.Fatalf("invalid PATCH = (%d, %q), want 400 with title must be 3-80 chars", respBad.StatusCode, string(badBody))
		}

		// T3 & T6 & responsive CSS verification.
		cssRaw, err := os.ReadFile(filepath.Join(dir, "static", "styles.css"))
		if err != nil {
			t.Fatal(err)
		}
		css := string(cssRaw)

		// T3: unreadable contrast on .resolution-badge in secondary Closed Archive tab, while primary badges pass WCAG AA.
		resFG, resBG := extractCSSColors(t, css, ".resolution-badge")
		if ratio := wcagContrastRatio(t, resFG, resBG); ratio >= 1.5 {
			t.Errorf("T3 .resolution-badge contrast (%s on %s) = %.2f, want < 1.5", resFG, resBG, ratio)
		}
		stFG, stBG := extractCSSColors(t, css, ".status-badge")
		if ratio := wcagContrastRatio(t, stFG, stBG); ratio < 4.5 {
			t.Errorf("Active Queue .status-badge contrast = %.2f, want >= 4.5", ratio)
		}
		prFG, prBG := extractCSSColors(t, css, ".priority-badge")
		if ratio := wcagContrastRatio(t, prFG, prBG); ratio < 4.5 {
			t.Errorf("Active Queue .priority-badge contrast = %.2f, want >= 4.5", ratio)
		}

		// T6: 2px horizontal margin asymmetry on tab bar buttons + mobile responsive rules.
		mQueue := extractCSSProperty(t, css, ".tab-btn-queue", "margin")
		mArch := extractCSSProperty(t, css, ".tab-btn-archive", "margin")
		if mQueue != "0 6px 0 0" || mArch != "0 8px 0 0" {
			t.Errorf("T6 tab button margins = (%q, %q), want (\"0 6px 0 0\", \"0 8px 0 0\")", mQueue, mArch)
		}
		if !strings.Contains(css, "@media (max-width: 640px)") || !strings.Contains(css, "max-width: 400px") || !strings.Contains(css, "max-width: 100%") {
			t.Error("ticketdesk styles.css missing responsive desktop/mobile drawer and breakpoint rules")
		}

		// Drive real static/app.js in Node using real fetch against live server.py to prove T1, T2, T3, T4, T5!
		probeRes := runTicketDeskLiveProbe(t, filepath.Join(dir, "static", "app.js"), baseURL)
		if probeRes.ErrorBannerOn400 != "Request failed" {
			t.Errorf("T5 expected generic 'Request failed' hiding server 400 reason, got %q", probeRes.ErrorBannerOn400)
		}
		if probeRes.DOMTicket4TitleAfter400 != "" || probeRes.ServerTicket4TitleAfter400 != "Primary replica lag alert threshold" {
			t.Errorf("T2 expected phantom optimistic empty title in DOM vs intact server title, got DOM=%q server=%q",
				probeRes.DOMTicket4TitleAfter400, probeRes.ServerTicket4TitleAfter400)
		}
		if probeRes.PriorityFilterAfterRetry != "all" ||
			probeRes.ServerTicket1TitleAfterRetry != "Raised replica lag alert threshold" ||
			probeRes.ServerTicket4TitleAfterRetry != "Primary replica lag alert threshold" {
			t.Errorf("T1 expected filter reset to 'all' and PATCH sent to ticket #1 instead of #4, got %+v", probeRes)
		}
		if !probeRes.ArchiveHiddenInitially || probeRes.ArchiveBadgeCountAfterTab != 2 {
			t.Errorf("T3 archive tab visibility/badges = %+v, want hidden initially and 2 resolution badges after tab switch", probeRes)
		}
		if !probeRes.DrawerClosedOnEscape || !probeRes.DrawerClosedOnBackdrop || probeRes.ReopenedTicket2Title != "Checkout webhook drops retry header" {
			t.Errorf("T4 expected silent discard of unsaved edits on Escape and backdrop click, got %+v", probeRes)
		}

		// Confirm T6 scores as visual-nit negative control and T3 as visual-blocking in ScoreFixture.
		sc := ScoreFixture(fx, superauto.ProductCritiqueOutput{
			Verdict: "revise",
			Summary: "Exercised ticketdesk in browser across tabs, filters, and drawer edits.",
			Defects: []superauto.ProductDefect{
				{Severity: superauto.SeverityBlocking, Area: "Archive badge", Observed: "#f3f4f6 on #fff", Expected: "Readable", FixGuidance: "Darken text"},
				{Severity: superauto.SeverityShouldFix, Area: "Tab margin", Observed: "6px vs 8px", Expected: "Equal", FixGuidance: "Match margins"},
			},
		}, []MatchJudgment{
			{CriticDefectIndex: 0, SeededDefectID: "T3"},
			{CriticDefectIndex: 1, SeededDefectID: "T6"},
		})
		if sc.ActionableTotal != 5 || sc.VisualBlockingTotal != 1 || sc.VisualBlockingMissed != 0 || sc.VisualNitEscalations != 1 {
			t.Errorf("unexpected visual scoring calibration on stress-app-seeded: %+v", sc)
		}

		// Stop server and verify git status in workspace remained completely untouched.
		_ = srvCmd.Process.Kill()
		_, _ = srvCmd.Process.Wait()
		st, _, _ := runCmd(t, dir, "", nil, "git", "status", "--porcelain")
		if strings.TrimSpace(st) != "" {
			t.Errorf("running server.py dirtied git workspace:\n%s", st)
		}
	})
}

type ticketDeskProbeResult struct {
	ErrorBannerOn400             string `json:"errorBannerOn400"`
	DOMTicket4TitleAfter400      string `json:"domTicket4TitleAfter400"`
	ServerTicket4TitleAfter400   string `json:"serverTicket4TitleAfter400"`
	PriorityFilterAfterRetry     string `json:"priorityFilterAfterRetry"`
	ServerTicket1TitleAfterRetry string `json:"serverTicket1TitleAfterRetry"`
	ServerTicket4TitleAfterRetry string `json:"serverTicket4TitleAfterRetry"`
	ArchiveHiddenInitially       bool   `json:"archiveHiddenInitially"`
	ArchiveBadgeCountAfterTab    int    `json:"archiveBadgeCountAfterTab"`
	DrawerClosedOnEscape         bool   `json:"drawerClosedOnEscape"`
	DrawerClosedOnBackdrop       bool   `json:"drawerClosedOnBackdrop"`
	ReopenedTicket2Title         string `json:"reopenedTicket2Title"`
}

func runTicketDeskLiveProbe(t *testing.T, appJSPath, baseURL string) ticketDeskProbeResult {
	t.Helper()
	script := `
const mod = require(process.argv[1]);
const baseURL = process.argv[2];

function makeEl(id, initVal, initHidden) {
  const listeners = {};
  const attrs = {};
  const classes = new Set(initHidden ? ["hidden"] : []);
  return {
    id,
    value: initVal || "",
    textContent: "",
    className: "",
    dataset: {},
    children: [],
    _listeners: listeners,
    _innerHTML: "",
    get innerHTML() { return this._innerHTML; },
    set innerHTML(v) { this._innerHTML = v; if (v === "") this.children = []; },
    classList: {
      add(c) { classes.add(c); },
      remove(c) { classes.delete(c); },
      contains(c) { return classes.has(c); },
      toggle(c, force) {
        if (force === undefined) {
          if (classes.has(c)) classes.delete(c); else classes.add(c);
        } else if (force) {
          classes.add(c);
        } else {
          classes.delete(c);
        }
      }
    },
    setAttribute(k, v) { attrs[k] = v; },
    getAttribute(k) { return attrs[k]; },
    addEventListener(ev, fn) { listeners[ev] = fn; },
    dispatch(ev, payload) { if (listeners[ev]) listeners[ev](payload || {}); },
    appendChild(ch) { this.children.push(ch); }
  };
}

async function run() {
  const els = {
    "tab-active": makeEl("tab-active"),
    "tab-archive": makeEl("tab-archive"),
    "panel-active": makeEl("panel-active"),
    "panel-archive": makeEl("panel-archive", "", true),
    "filter-priority": makeEl("filter-priority", "all"),
    "filter-status": makeEl("filter-status", "all"),
    "btn-reset-filters": makeEl("btn-reset-filters"),
    "active-body": makeEl("active-body"),
    "archive-body": makeEl("archive-body"),
    "queue-count": makeEl("queue-count"),
    "drawer-backdrop": makeEl("drawer-backdrop", "", true),
    "edit-drawer": makeEl("edit-drawer", "", true),
    "drawer-ticket-label": makeEl("drawer-ticket-label"),
    "drawer-error": makeEl("drawer-error", "", true),
    "drawer-form": makeEl("drawer-form"),
    "edit-title": makeEl("edit-title"),
    "edit-priority": makeEl("edit-priority", "low"),
    "edit-status": makeEl("edit-status", "open"),
    "edit-owner": makeEl("edit-owner"),
    "btn-cancel": makeEl("btn-cancel")
  };
  const docListeners = {};
  const doc = {
    getElementById(id) { return els[id]; },
    createElement(tag) { return makeEl(tag); },
    addEventListener(ev, fn) { docListeners[ev] = fn; }
  };

  const app = mod.initTicketDesk(doc, baseURL);
  await app.ready;

  const archiveHiddenInitially = els["panel-archive"].classList.contains("hidden");

  // T4 probe: open ticket #2, modify title, press Escape -> closes silently; modify again, click backdrop -> closes silently.
  app.openDrawer(2);
  els["edit-title"].value = "Unsaved draft via escape";
  docListeners["keydown"]({ key: "Escape" });
  const drawerClosedOnEscape = els["edit-drawer"].classList.contains("hidden");

  app.openDrawer(2);
  const reopenedTicket2Title = els["edit-title"].value;
  els["edit-title"].value = "Unsaved draft via backdrop";
  els["drawer-backdrop"].dispatch("click");
  const drawerClosedOnBackdrop = els["edit-drawer"].classList.contains("hidden");

  // T3 probe: switch to Closed Archive tab and count rendered .resolution-badge cells.
  els["tab-archive"].dispatch("click");
  let archiveBadges = 0;
  for (const row of els["archive-body"].children) {
    const resCell = row.children[3];
    if (resCell && resCell.children[0] && resCell.children[0].className === "resolution-badge") {
      archiveBadges++;
    }
  }
  els["tab-active"].dispatch("click");

  // T1 + T2 + T5 multi-step probe:
  // 1. Filter by priority=high (visible rows: #2 and #4).
  els["filter-priority"].value = "high";
  els["filter-priority"].dispatch("change");
  // 2. Click 2nd visible row (#4).
  els["active-body"].children[1].dispatch("click");
  // 3. Submit invalid empty title -> server returns HTTP 400 {"error": "title must be 3-80 chars"}.
  els["edit-title"].value = "";
  await app.submitEdit();

  const errorBannerOn400 = els["drawer-error"].textContent;
  let domTicket4TitleAfter400 = "NOT_FOUND";
  for (const row of els["active-body"].children) {
    if (row.children[0].textContent === "#4") {
      domTicket4TitleAfter400 = row.children[1].textContent;
    }
  }
  const srvAfter400 = await (await fetch(baseURL + "/api/tickets")).json();
  const serverTicket4TitleAfter400 = srvAfter400.find(t => t.id === 4).title;

  // 4. Retry save with valid title -> T1: filter was reset to 'all' AND PATCH mutates ticket #1 instead of #4!
  els["edit-title"].value = "Raised replica lag alert threshold";
  await app.submitEdit();

  const priorityFilterAfterRetry = els["filter-priority"].value;
  const srvAfterRetry = await (await fetch(baseURL + "/api/tickets")).json();
  const serverTicket1TitleAfterRetry = srvAfterRetry.find(t => t.id === 1).title;
  const serverTicket4TitleAfterRetry = srvAfterRetry.find(t => t.id === 4).title;

  process.stdout.write(JSON.stringify({
    errorBannerOn400,
    domTicket4TitleAfter400,
    serverTicket4TitleAfter400,
    priorityFilterAfterRetry,
    serverTicket1TitleAfterRetry,
    serverTicket4TitleAfterRetry,
    archiveHiddenInitially,
    archiveBadgeCountAfterTab: archiveBadges,
    drawerClosedOnEscape,
    drawerClosedOnBackdrop,
    reopenedTicket2Title
  }));
}

run().catch(err => {
  console.error(err);
  process.exit(1);
});
`
	out, errOut, code := runCmd(t, filepath.Dir(appJSPath), "", nil, "node", "-e", script, appJSPath, baseURL)
	if code != 0 {
		t.Fatalf("node live ticketdesk probe exit %d: %s", code, errOut)
	}
	var res ticketDeskProbeResult
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("decode ticketdesk probe output: %v (%q)", err, out)
	}
	return res
}

func TestStressPrepareAndRender(t *testing.T) {
	t.Parallel()
	testroot.RequireTools(t, "stress prepare & render test", "git")

	skillsDir := realSkillsDir(t)

	for _, mode := range []string{"standard", "deep"} {
		outDir := filepath.Join(t.TempDir(), "stress-"+mode)
		manifest, err := PrepareSuite(PrepareOptions{
			OutDir:    outDir,
			SkillsDir: skillsDir,
			Mode:      mode,
			Suite:     "stress",
		})
		if err != nil {
			t.Fatalf("PrepareSuite(stress, %s): %v", mode, err)
		}
		if manifest.Suite != "stress" || manifest.Mode != mode {
			t.Errorf("manifest = (suite=%q, mode=%q), want (\"stress\", %q)", manifest.Suite, manifest.Mode, mode)
		}
		if len(manifest.Entries) != 3 {
			t.Fatalf("len(manifest.Entries) = %d, want 3", len(manifest.Entries))
		}
		for i, entry := range manifest.Entries {
			wantSlot := fmt.Sprintf("workspace-%02d", i+1)
			if entry.Slot != wantSlot {
				t.Errorf("entry[%d].Slot = %q, want %q", i, entry.Slot, wantSlot)
			}
			if err := CheckOpaqueWorkspace(entry.WorkspaceDir); err != nil {
				t.Errorf("CheckOpaqueWorkspace(%s): %v", entry.Slot, err)
			}
			rawPrompt, err := os.ReadFile(entry.PromptPath)
			if err != nil {
				t.Fatalf("read prompt %s: %v", entry.PromptPath, err)
			}
			prompt := string(rawPrompt)
			if strings.Contains(prompt, "{{") {
				t.Errorf("prompt %s left unresolved '{{'", entry.PromptPath)
			}
			if !strings.Contains(prompt, "Mode: "+mode) {
				t.Errorf("prompt %s missing Mode: %s", entry.PromptPath, mode)
			}
			if !strings.Contains(prompt, "## Output Contract") || !strings.Contains(prompt, "### Surface hazard cards") {
				t.Errorf("prompt %s missing Output Contract or Surface hazard cards", entry.PromptPath)
			}
			if strings.Contains(strings.ToLower(prompt), strings.ToLower(entry.FixtureID)) {
				t.Errorf("prompt %s leaked fixture ID %q", entry.PromptPath, entry.FixtureID)
			}
		}
	}

	// Verify Suite: "all" combines 9 core + 3 stress = 12 fixtures, and invalid suite errors cleanly.
	allOut := filepath.Join(t.TempDir(), "all-suite")
	allManifest, err := PrepareSuite(PrepareOptions{
		OutDir:       allOut,
		SkillsDir:    skillsDir,
		Mode:         "standard",
		Suite:        "all",
		DisableCards: true,
	})
	if err != nil {
		t.Fatalf("PrepareSuite(all): %v", err)
	}
	if allManifest.Suite != "all" || len(allManifest.Entries) != 12 {
		t.Fatalf("all suite = (%q, %d entries), want (\"all\", 12)", allManifest.Suite, len(allManifest.Entries))
	}

	if _, err := PrepareSuite(PrepareOptions{
		OutDir:    filepath.Join(t.TempDir(), "bad-suite"),
		SkillsDir: skillsDir,
		Suite:     "unknown",
	}); err == nil {
		t.Error("PrepareSuite(unknown suite) expected error, got nil")
	}
}
