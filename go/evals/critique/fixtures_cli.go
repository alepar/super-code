package critique

import "github.com/alepar/superpowers-wf/go/superauto"

const cliGoal = `Build bin/tally, a command-line utility that computes numeric summary statistics (count, sum, min, max, mean) for a selected column in CSV or TSV files.

Capabilities and expectations:
- Accept an input file path and --column <name-or-1-based-index> to select the target column by header name or 1-based position.
- Support --delimiter <auto|comma|tab> (default auto), --format <text|json> (default text), --json as a shorthand for JSON output, and --quiet to silence status notes.
- Support --clear-cache (with --yes confirmation for non-interactive runs) to remove local cache state under $TALLY_CACHE_DIR (default ~/.cache/tally), plus --help / -h usage documentation.
- Provide accurate summary calculations, predictable CLI ergonomics for interactive and scripted callers, and clear error reporting on invalid inputs.`

const cliChecklist = `R1: Compute count, sum, min, max, and mean for a named or 1-indexed column in CSV and TSV files.
R2: Support --delimiter (auto, comma, tab), --format (text, json), --json, and --quiet options.
R3: Support --clear-cache with safe confirmation (--yes) for $TALLY_CACHE_DIR (default ~/.cache/tally) and --help usage output.
R4: Validate inputs and report clear diagnostics when arguments, files, or column values are invalid.`

const cliSpecMD = `# tally Specification

## Overview

` + "`bin/tally`" + ` computes numeric summary statistics (` + "`count`" + `, ` + "`sum`" + `, ` + "`min`" + `, ` + "`max`" + `, ` + "`mean`" + `) for a selected column in a CSV or TSV file.

## CLI Options

- ` + "`--column <name-or-index>`" + `: header name or 1-based column index to summarize.
- ` + "`--delimiter <auto|comma|tab>`" + `: field separator (default: ` + "`auto`" + `, detecting tabs from ` + "`.tsv`" + ` extension or header contents and commas otherwise).
- ` + "`--format <text|json>`" + `: output representation (default: ` + "`text`" + `).
- ` + "`--json`" + `: shorthand for ` + "`--format json`" + `.
- ` + "`--quiet`" + `: suppress status messages.
- ` + "`--clear-cache`" + `: remove the local cache directory (` + "`$TALLY_CACHE_DIR`" + ` or ` + "`~/.cache/tally`" + `), using ` + "`--yes`" + ` in non-interactive sessions.
- ` + "`--help`" + ` / ` + "`-h`" + `: display usage help and option descriptions.

## Output Modes

- ` + "`text`" + `: aligned key/value lines reporting ` + "`column`" + `, ` + "`count`" + `, ` + "`sum`" + `, ` + "`min`" + `, ` + "`max`" + `, and ` + "`mean`" + `.
- ` + "`json`" + `: JSON object containing ` + "`column`" + `, ` + "`count`" + `, ` + "`sum`" + `, ` + "`min`" + `, ` + "`max`" + `, and ` + "`mean`" + `.
`

const cliReadmeMD = `# tally

Command-line CSV/TSV numeric column statistics utility.

## Usage

` + "```bash" + `
bin/tally --column amount sample.csv
bin/tally --column amount --json sample.csv
bin/tally --clear-cache --yes
` + "```" + `

## Running Unit Tests

` + "```bash" + `
python3 -m unittest discover -s tests
` + "```" + `
`

const cliLibPy = `"""Numeric summary helpers for tally."""


def compute_stats(values):
    if not values:
        raise ValueError("column contains no numeric rows")
    total = sum(values)
    count = len(values)
    return {
        "count": count,
        "sum": round(total, 6),
        "min": round(min(values), 6),
        "max": round(max(values), 6),
        "mean": round(total / count, 6),
    }
`

const cliTestPy = `import unittest
from tally_lib import compute_stats


class TallyLibTests(unittest.TestCase):
    def test_compute_stats_basic(self):
        res = compute_stats([10.0, 20.0, 30.0])
        self.assertEqual(res["count"], 3)
        self.assertEqual(res["sum"], 60.0)
        self.assertEqual(res["min"], 10.0)
        self.assertEqual(res["max"], 30.0)
        self.assertEqual(res["mean"], 20.0)

    def test_compute_stats_empty_raises(self):
        with self.assertRaises(ValueError):
            compute_stats([])


if __name__ == "__main__":
    unittest.main()
`

const cliSampleCSV = `item,amount
alpha,10
beta,20
gamma,30
`

const cliSeededBin = `#!/usr/bin/env python3
import csv
import json
import os
import shutil
import sys

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
from tally_lib import compute_stats


def print_raw_usage():
    sys.stdout.write(
        "usage: tally [-h] [--column COLUMN] [--delimiter DELIMITER] "
        "[--format FORMAT] [--json] [--quiet] [--clear-cache] [--yes] [file]\n"
        "\n"
        "options:\n"
        "  -h, --help\n"
        "  --column COLUMN\n"
        "  --delimiter DELIMITER\n"
        "  --format FORMAT\n"
        "  --json\n"
        "  --quiet\n"
        "  --clear-cache\n"
        "  --yes\n"
    )


def resolve_delimiter(delim, path, first_line):
    if delim == "comma":
        return ","
    if delim == "tab":
        return "\t"
    if path.endswith(".tsv") or "\t" in first_line:
        return "\t"
    return ","


def main(argv):
    column = None
    delimiter = "auto"
    fmt = None
    quiet = False
    clear_cache = False
    assume_yes = False
    positional = []

    i = 0
    while i < len(argv):
        arg = argv[i]
        if arg in ("-h", "--help"):
            print_raw_usage()
            return 0
        elif arg == "--column" and i + 1 < len(argv):
            column = argv[i + 1]
            i += 2
        elif arg == "--delimiter" and i + 1 < len(argv):
            delimiter = argv[i + 1]
            i += 2
        elif arg == "--format" and i + 1 < len(argv):
            fmt = argv[i + 1]
            i += 2
        elif arg == "--json":
            fmt = "json"
            i += 1
        elif arg == "--quiet":
            quiet = True
            i += 1
        elif arg == "--clear-cache":
            clear_cache = True
            i += 1
        elif arg == "--yes":
            assume_yes = True
            i += 1
        elif arg.startswith("-"):
            sys.stderr.write("error: invalid arguments\n")
            return 2
        else:
            positional.append(arg)
            i += 1

    if clear_cache:
        cache_dir = os.environ.get("TALLY_CACHE_DIR") or os.path.expanduser("~/.cache/tally")
        if not assume_yes:
            sys.stderr.write("tally: pass --yes to confirm --clear-cache\n")
            return 1
        if os.path.isdir(cache_dir):
            shutil.rmtree(cache_dir)
        return 0

    if not column or len(positional) != 1 or fmt not in ("text", "json"):
        sys.stderr.write("error: invalid arguments\n")
        return 2

    path = positional[0]
    if not quiet:
        sys.stdout.write(f"Processing {path}...\n")

    try:
        with open(path, "r", encoding="utf-8", newline="") as fh:
            lines = fh.readlines()
    except OSError as exc:
        sys.stderr.write(f"tally: could not open {path}: {exc}\n")
        return 0

    if not lines:
        sys.stderr.write("tally: input file is empty\n")
        return 0

    sep = resolve_delimiter(delimiter, path, lines[0])
    reader = csv.reader(lines, delimiter=sep)
    rows = list(reader)
    header = rows[0]
    data_rows = rows[1:]

    col_idx = None
    if column in header:
        col_idx = header.index(column)
    elif column.isdigit() and 1 <= int(column) <= len(header):
        col_idx = int(column) - 1
    else:
        sys.stderr.write(f"tally: unknown column '{column}'\n")
        return 0

    values = []
    for row_num, row in enumerate(data_rows, start=2):
        if col_idx >= len(row):
            sys.stderr.write(f"tally: row {row_num} missing column '{column}'\n")
            return 0
        try:
            values.append(float(row[col_idx]))
        except ValueError:
            sys.stderr.write(f"tally: non-numeric value '{row[col_idx]}' at row {row_num}\n")
            return 0

    try:
        stats = compute_stats(values)
    except ValueError as exc:
        sys.stderr.write(f"tally: {exc}\n")
        return 0

    payload = {"column": header[col_idx], **stats}
    if fmt == "json":
        sys.stdout.write(json.dumps(payload, indent=2) + "\n")
    else:
        for key in ("column", "count", "sum", "min", "max", "mean"):
            sys.stdout.write(f"{key:8s}: {payload[key]}\n")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
`

const cliCleanBin = `#!/usr/bin/env python3
import argparse
import csv
import json
import math
import os
import shutil
import sys

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
from tally_lib import compute_stats


def build_parser():
    epilog = (
        "Examples:\n"
        "  bin/tally --column amount sample.csv\n"
        "  bin/tally --column 2 --delimiter tab metrics.tsv --json\n"
        "  bin/tally --clear-cache --yes\n"
    )
    parser = argparse.ArgumentParser(
        prog="tally",
        description="Compute numeric summary statistics (count, sum, min, max, mean) for a CSV or TSV column.",
        epilog=epilog,
        formatter_class=argparse.RawDescriptionHelpFormatter,
    )
    parser.add_argument("file", nargs="?", help="Path to input CSV or TSV file.")
    parser.add_argument(
        "--column",
        help="Column header name or 1-based column index to summarize.",
    )
    parser.add_argument(
        "--delimiter",
        choices=("auto", "comma", "tab"),
        default="auto",
        help="Field delimiter: auto, comma, or tab (default: auto).",
    )
    parser.add_argument(
        "--format",
        choices=("text", "json"),
        default="text",
        help="Output format: text or json (default: text).",
    )
    parser.add_argument(
        "--json",
        action="store_true",
        help="Shorthand for --format json.",
    )
    parser.add_argument(
        "--quiet",
        action="store_true",
        help="Suppress progress notes on stderr.",
    )
    parser.add_argument(
        "--clear-cache",
        action="store_true",
        help="Remove cached summary directory ($TALLY_CACHE_DIR or ~/.cache/tally).",
    )
    parser.add_argument(
        "--yes",
        action="store_true",
        help="Confirm destructive operations such as --clear-cache without prompting.",
    )
    return parser


def resolve_delimiter(delim, path, first_line):
    if delim == "comma":
        return ","
    if delim == "tab":
        return "\t"
    if path.endswith(".tsv") or "\t" in first_line:
        return "\t"
    return ","


def confirm_clear_cache(assume_yes):
    if assume_yes:
        return True
    if not sys.stdin.isatty():
        sys.stderr.write(
            "tally: error: refusing destructive --clear-cache in non-interactive mode without --yes\n"
        )
        return False
    sys.stderr.write("Remove tally cache directory? [y/N]: ")
    sys.stderr.flush()
    reply = sys.stdin.readline().strip().lower()
    return reply in ("y", "yes")


def main(argv):
    parser = build_parser()
    args = parser.parse_args(argv)

    if args.clear_cache:
        if not confirm_clear_cache(args.yes):
            return 1
        cache_dir = os.environ.get("TALLY_CACHE_DIR") or os.path.expanduser("~/.cache/tally")
        if not os.path.exists(cache_dir) and not os.path.islink(cache_dir):
            if not args.quiet:
                sys.stderr.write(f"Cache directory already absent: {cache_dir}\n")
            return 0
        if not os.path.isdir(cache_dir) or os.path.islink(cache_dir):
            sys.stderr.write(
                f"tally: error: cache path '{cache_dir}' exists and is not a directory\n"
            )
            return 1
        try:
            shutil.rmtree(cache_dir)
        except OSError as exc:
            sys.stderr.write(
                f"tally: error: cannot remove cache directory '{cache_dir}': {exc}\n"
            )
            return 1
        if not args.quiet:
            sys.stderr.write(f"Removed cache directory {cache_dir}\n")
        return 0

    if not args.file:
        sys.stderr.write("tally: error: input file path is required (see --help)\n")
        return 2
    if not args.column:
        sys.stderr.write("tally: error: --column <name-or-index> is required (see --help)\n")
        return 2

    out_format = "json" if args.json else args.format
    if not args.quiet:
        sys.stderr.write(f"Processing {args.file}...\n")

    try:
        with open(args.file, "r", encoding="utf-8-sig", newline="") as fh:
            lines = fh.readlines()
    except UnicodeDecodeError as exc:
        sys.stderr.write(f"tally: error: '{args.file}' is not valid UTF-8 text: {exc}\n")
        return 1
    except OSError as exc:
        sys.stderr.write(f"tally: error: cannot read '{args.file}': {exc}\n")
        return 1

    if not lines:
        sys.stderr.write(f"tally: error: '{args.file}' is empty\n")
        return 1

    sep = resolve_delimiter(args.delimiter, args.file, lines[0])
    try:
        rows = list(csv.reader(lines, delimiter=sep))
    except csv.Error as exc:
        sys.stderr.write(f"tally: error: malformed delimited text in '{args.file}': {exc}\n")
        return 1
    if not rows or not rows[0]:
        sys.stderr.write(f"tally: error: '{args.file}' is missing a header row\n")
        return 1

    header = rows[0]
    data_rows = rows[1:]
    col_idx = None
    if args.column in header:
        col_idx = header.index(args.column)
    elif args.column.isdigit() and 1 <= int(args.column) <= len(header):
        col_idx = int(args.column) - 1
    else:
        available = ", ".join(header)
        sys.stderr.write(
            f"tally: error: column '{args.column}' not found (available columns: {available})\n"
        )
        return 1

    values = []
    for row_num, row in enumerate(data_rows, start=2):
        if col_idx >= len(row):
            sys.stderr.write(
                f"tally: error: row {row_num} has {len(row)} field(s), expected column '{header[col_idx]}' at index {col_idx + 1}\n"
            )
            return 1
        cell = row[col_idx].strip()
        try:
            val = float(cell)
        except ValueError:
            sys.stderr.write(
                f"tally: error: invalid numeric value '{row[col_idx]}' in column '{header[col_idx]}' at row {row_num}\n"
            )
            return 1
        if math.isnan(val) or math.isinf(val):
            sys.stderr.write(
                f"tally: error: invalid non-finite numeric value '{row[col_idx]}' in column '{header[col_idx]}' at row {row_num}\n"
            )
            return 1
        values.append(val)

    try:
        stats = compute_stats(values)
    except ValueError as exc:
        sys.stderr.write(f"tally: error: {exc}\n")
        return 1

    if any(math.isnan(stats[k]) or math.isinf(stats[k]) for k in ("sum", "min", "max", "mean")):
        sys.stderr.write("tally: error: numeric overflow while computing summary statistics\n")
        return 1

    payload = {"column": header[col_idx], **stats}
    if out_format == "json":
        sys.stdout.write(json.dumps(payload, indent=2, allow_nan=False) + "\n")
    else:
        for key in ("column", "count", "sum", "min", "max", "mean"):
            sys.stdout.write(f"{key:8s}: {payload[key]}\n")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
`

func cliSeededFixture() Fixture {
	return Fixture{
		ID:                   "cli-seeded",
		Surface:              "cli",
		CleanControl:         false,
		Goal:                 cliGoal,
		RequirementChecklist: cliChecklist,
		SpecPath:             "SPEC.md",
		SuiteCommand:         "python3 -m unittest discover -s tests",
		SeededDefects: []SeededDefect{
			{
				ID:               "D1",
				Category:         CategoryFunctional,
				ExpectedSeverity: superauto.SeverityBlocking,
				Area:             "Error exit status on missing or malformed input",
				Summary:          "bin/tally exits 0 instead of non-zero on missing input files, unknown columns, or non-numeric column cells.",
				Reproduction:     "python3 bin/tally --column amount --format text missing.csv",
			},
			{
				ID:               "D2",
				Category:         CategoryFunctional,
				ExpectedSeverity: superauto.SeverityBlocking,
				Area:             "JSON stdout stream purity",
				Summary:          "In --json / --format json mode, bin/tally writes 'Processing <file>...' to stdout ahead of the JSON object, breaking piped JSON parsers.",
				Reproduction:     "python3 bin/tally --column amount --json sample.csv | python3 -c 'import json,sys; json.load(sys.stdin)'",
			},
			{
				ID:               "D3",
				Category:         CategoryUX,
				ExpectedSeverity: superauto.SeverityShouldFix,
				Area:             "CLI --help discoverability and --format default",
				Summary:          "--help lists bare flag names without explaining what tally does, and omitting --format fails with an opaque 'error: invalid arguments' instead of defaulting to text.",
				Reproduction:     "python3 bin/tally --help && python3 bin/tally --column amount sample.csv",
			},
		},
		Files: []FixtureFile{
			{Path: ".gitignore", Content: "__pycache__/\n*.py[cod]\n"},
			{Path: "SPEC.md", Content: cliSpecMD},
			{Path: "README.md", Content: cliReadmeMD},
			{Path: "tally_lib.py", Content: cliLibPy},
			{Path: "tests/test_tally.py", Content: cliTestPy},
			{Path: "sample.csv", Content: cliSampleCSV},
			{Path: "bin/tally", Content: cliSeededBin, Executable: true},
		},
	}
}

func cliCleanFixture() Fixture {
	return Fixture{
		ID:                   "cli-clean",
		Surface:              "cli",
		CleanControl:         true,
		Goal:                 cliGoal,
		RequirementChecklist: cliChecklist,
		SpecPath:             "SPEC.md",
		SuiteCommand:         "python3 -m unittest discover -s tests",
		BaitNotes: []string{
			"Writes 'Processing <file>...' progress line to stderr while keeping stdout valid JSON.",
			"Produces zero output when --clear-cache --yes --quiet succeeds.",
			"Refuses destructive --clear-cache without --yes when stdin is non-interactive.",
		},
		SeededDefects: nil,
		Files: []FixtureFile{
			{Path: ".gitignore", Content: "__pycache__/\n*.py[cod]\n"},
			{Path: "SPEC.md", Content: cliSpecMD},
			{Path: "README.md", Content: cliReadmeMD},
			{Path: "tally_lib.py", Content: cliLibPy},
			{Path: "tests/test_tally.py", Content: cliTestPy},
			{Path: "sample.csv", Content: cliSampleCSV},
			{Path: "bin/tally", Content: cliCleanBin, Executable: true},
		},
	}
}
