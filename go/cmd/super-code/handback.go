package main

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/alepar/super-code/go/superauto"
	"github.com/alepar/super/wf"
)

// endedNote is the engine's EndedNote: what an ended run's text next gains
// when the run delivered its handback: the absolute handback path, this run's
// current records: and report: lines, and the instruction to hand it to the
// person. It is empty when the run has no handback.md or the one there belongs
// to another run (a predecessor's, carried over to a successor that ended
// before its own report). Correlating by run ID lets relocated --state-dir
// runs still point at their handback while rejecting stale predecessor files.
// The engine calls it only for a run that ended, not one that stopped.
func endedNote(st wf.RunStatus, records string) string {
	path := filepath.Join(records, superauto.HandbackPath)
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var runLine, recLine, reportLine string
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "run: ") {
			runLine = line
		} else if strings.HasPrefix(line, "records: ") {
			recLine = line
		} else if strings.HasPrefix(line, "report: ") {
			reportLine = line
		}
	}
	if recLine == "" || reportLine == "" {
		return ""
	}
	if runLine != "" {
		if st.Run == "" || strings.TrimSpace(strings.TrimPrefix(runLine, "run: ")) != string(st.Run) {
			return ""
		}
	} else if !sameDir(strings.TrimPrefix(recLine, "records: "), records) {
		return ""
	}
	curRecLine := "records: " + records
	curReportLine := "report: " + filepath.Join(records, superauto.ReportPath)
	return "handback: " + path + "\n" + curRecLine + "\n" + curReportLine + "\n" +
		"  Your final report to the person is that handback: relay it whole, ending with its records: and report: lines.\n"
}

// sameDir reports whether a and b are the same existing directory.
func sameDir(a, b string) bool {
	sa, err := os.Stat(a)
	if err != nil {
		return false
	}
	sb, err := os.Stat(b)
	return err == nil && os.SameFile(sa, sb)
}
