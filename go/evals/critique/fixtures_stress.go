package critique

import "github.com/alepar/superpowers-wf/go/superauto"

// StressCatalog returns the 3 held-out multi-step stress fixtures (2 multi-step
// defect repositories and 1 sibling control with realistic friction).
func StressCatalog() []Fixture {
	raw := []Fixture{
		stressPipelineSeededFixture(),
		stressPipelineCleanFixture(),
		stressAppSeededFixture(),
	}
	out := make([]Fixture, len(raw))
	for i, fx := range raw {
		out[i] = cloneFixture(fx)
	}
	return out
}

const logpackGoal = `Build bin/logpack, a multi-command Python 3 event-log bundler for initializing a local event store, importing JSONL event batches, exporting snapshots as JSONL or CSV, merging multiple JSONL streams, and computing grouped event summaries.

Capabilities and expectations:
- Support subcommands init, import, export, merge, and summary with a persisted workspace configuration file (.logpack.json) pointing to the active store path.
- Preserve structured event records (id, ts, level, service, message, tags) accurately across import, export, merge, and grouped summary workflows.
- Support configurable duplicate-ID handling in merge (--on-conflict keep-first|keep-last|error), strict field checking in import (--strict), and safe file output handling (--out with --force).
- Provide accurate command-line help, predictable non-interactive behavior, and clear diagnostics when inputs or flags are invalid.`

const logpackChecklist = `R1: Initialize workspace store configuration (.logpack.json) via init and support importing validated JSONL event records into the active store (with optional --strict field checking).
R2: Export stored events in jsonl (default) or csv format to stdout or --out <path>, requiring --force or confirmation before overwriting an existing output file.
R3: Merge two JSONL event files via merge with configurable duplicate-ID resolution (--on-conflict keep-first|keep-last|error).
R4: Summarize stored events via summary with grouping by level, service, or tag in text or --json format, and provide complete --help usage documentation across subcommands.`

const logpackSpecMD = `# logpack Specification

## Overview

` + "`bin/logpack`" + ` manages structured application event logs stored as newline-delimited JSON (` + "`JSONL`" + `). Workspace configuration lives in ` + "`.logpack.json`" + ` (` + "`{\"store\": \".logpack/store.jsonl\"}`" + ` by default).

## Event Record Schema

Each JSONL record is a JSON object with:
- ` + "`id`" + ` (string, required): unique event identifier.
- ` + "`ts`" + ` (string, required): ISO-8601 timestamp (e.g. ` + "`2026-03-14T09:15:02.450+00:00`" + `).
- ` + "`level`" + ` (string, required): one of ` + "`debug`" + `, ` + "`info`" + `, ` + "`warn`" + `, ` + "`error`" + `.
- ` + "`service`" + ` (string, required): emitting service name.
- ` + "`message`" + ` (string, required): human-readable event text.
- ` + "`tags`" + ` (array of strings, optional): classification labels (defaults to ` + "`[]`" + `).

## Subcommands

- ` + "`logpack init [--store <path>] [--quiet]`" + `: create or update ` + "`.logpack.json`" + ` with the target store path (default ` + "`.logpack/store.jsonl`" + `) and ensure the store file exists.
- ` + "`logpack import [--store <path>] [--strict] [--quiet] <input.jsonl>`" + `: validate and append records from ` + "`<input.jsonl>`" + ` into the store. With ` + "`--strict`" + `, reject records containing unknown top-level fields.
- ` + "`logpack export [--store <path>] [--format <jsonl|csv>] [--level <level>] [--out <path>] [--force] [--quiet]`" + `: write stored records in ` + "`jsonl`" + ` (default) or ` + "`csv`" + ` format to stdout or ` + "`--out <path>`" + `. Existing output files require ` + "`--force`" + ` or interactive confirmation.
- ` + "`logpack merge <file_a.jsonl> <file_b.jsonl> [--out <path>] [--on-conflict <keep-first|keep-last|error>] [--force] [--quiet]`" + `: combine two JSONL streams sorted by ` + "`ts`" + `, resolving duplicate ` + "`id`" + ` entries using ` + "`--on-conflict`" + ` (default ` + "`keep-last`" + `).
- ` + "`logpack summary [--store <path>] [--by-level | --by-service | --by-tag] [--json]`" + `: report total event count and grouped breakdown counts.
`

const logpackReadmeMD = `# logpack

Command-line JSONL event-log bundler and workspace store utility.

## Quickstart

` + "```bash" + `
python3 bin/logpack init
python3 bin/logpack import data/events_a.jsonl
python3 bin/logpack summary --by-tag --json
python3 bin/logpack export --out snapshot.jsonl --force
python3 bin/logpack merge data/events_a.jsonl data/events_b.jsonl --on-conflict keep-last --out combined.jsonl --force
` + "```" + `

## Running Unit Tests

` + "```bash" + `
python3 -m unittest discover -s tests
` + "```" + `
`

const logpackEventsA = `{"id": "evt-101", "ts": "2026-03-14T09:15:02.450+00:00", "level": "info", "service": "gateway", "message": "TLS listener ready", "tags": ["auth", "edge"]}
{"id": "evt-102", "ts": "2026-03-14T09:15:04.120+00:00", "level": "warn", "service": "billing", "message": "Retry ceiling reached for webhook", "tags": ["billing"]}
{"id": "evt-103", "ts": "2026-03-14T09:15:07.805+00:00", "level": "error", "service": "storage", "message": "Replica read timeout after 250ms", "tags": ["db", "replica"]}
{"id": "evt-104", "ts": "2026-03-14T09:15:09.010+00:00", "level": "info", "service": "gateway", "message": "Session token refreshed", "tags": ["auth"]}
`

const logpackEventsB = `{"id": "evt-104", "ts": "2026-03-14T09:15:09.990+00:00", "level": "warn", "service": "gateway", "message": "Session token refresh superseded", "tags": ["auth", "audit"]}
{"id": "evt-105", "ts": "2026-03-14T09:15:12.300+00:00", "level": "info", "service": "scheduler", "message": "Nightly compaction finished", "tags": ["ops"]}
{"id": "evt-106", "ts": "2026-03-14T09:15:15.005+00:00", "level": "debug", "service": "billing", "message": " ledger batch committed", "tags": ["billing", "batch"]}
{"id": "evt-107", "ts": "2026-03-14T09:15:18.750+00:00", "level": "error", "service": "storage", "message": "Checksum mismatch on segment 14", "tags": ["db"]}
`

const logpackLibPy = `"""Core validation, merging, and aggregation helpers for logpack."""

from datetime import datetime, timezone

VALID_LEVELS = ("debug", "info", "warn", "error")
KNOWN_FIELDS = ("id", "ts", "level", "service", "message", "tags")
DEFAULT_STORE = ".logpack/store.jsonl"
CONFIG_FILE = ".logpack.json"


def parse_timestamp_utc(ts_val, prefix=""):
    if not isinstance(ts_val, str) or not ts_val.strip() or ("T" not in ts_val and "t" not in ts_val):
        raise ValueError(f"{prefix}field 'ts' must be an ISO-8601 timestamp string")
    try:
        raw = ts_val.strip()
        dt = datetime.fromisoformat(raw[:-1] + "+00:00" if raw.endswith(("Z", "z")) else raw)
    except ValueError as exc:
        raise ValueError(f"{prefix}invalid ISO-8601 timestamp '{ts_val}'") from exc
    return dt.replace(tzinfo=timezone.utc) if dt.tzinfo is None else dt.astimezone(timezone.utc)


def normalize_record(obj, strict=False, line_no=None):
    prefix = f"line {line_no}: " if line_no is not None else ""
    if not isinstance(obj, dict):
        raise ValueError(f"{prefix}expected JSON object")
    if strict:
        extra = sorted(k for k in obj.keys() if k not in KNOWN_FIELDS)
        if extra:
            raise ValueError(f"{prefix}unknown field(s) in strict mode: {', '.join(extra)}")

    rec_id = obj.get("id")
    if not isinstance(rec_id, str) or not rec_id.strip():
        raise ValueError(f"{prefix}field 'id' must be a non-empty string")
    ts_val = obj.get("ts")
    parse_timestamp_utc(ts_val, prefix=prefix)

    level = obj.get("level")
    if not isinstance(level, str) or level not in VALID_LEVELS:
        raise ValueError(f"{prefix}field 'level' must be one of {', '.join(VALID_LEVELS)}")
    service = obj.get("service")
    if not isinstance(service, str) or not service.strip():
        raise ValueError(f"{prefix}field 'service' must be a non-empty string")
    message = obj.get("message")
    if not isinstance(message, str):
        raise ValueError(f"{prefix}field 'message' must be a string")

    tags = obj.get("tags", [])
    if tags is None:
        tags = []
    if not isinstance(tags, list) or any(not isinstance(item, str) or not item.strip() for item in tags):
        raise ValueError(f"{prefix}field 'tags' must be a list of non-empty strings")

    return {
        "id": rec_id.strip(),
        "ts": ts_val.strip(),
        "level": level,
        "service": service.strip(),
        "message": message,
        "tags": [item.strip() for item in tags],
    }


def merge_records(records_a, records_b, policy="keep-last"):
    if policy not in ("keep-first", "keep-last", "error"):
        raise ValueError(f"unsupported conflict policy '{policy}'")
    merged = []
    index_by_id = {}
    for rec in list(records_a) + list(records_b):
        rec_id = rec["id"]
        if rec_id in index_by_id:
            if policy == "error":
                raise ValueError(f"duplicate event id '{rec_id}'")
            if policy == "keep-last":
                merged[index_by_id[rec_id]] = rec
        else:
            index_by_id[rec_id] = len(merged)
            merged.append(rec)
    merged.sort(key=lambda item: parse_timestamp_utc(item["ts"]))
    return merged


def summarize_records(records, group_by="level"):
    counts = {}
    if group_by == "tag":
        for rec in records:
            for tag in rec.get("tags", []):
                counts[tag] = counts.get(tag, 0) + 1
    elif group_by in ("level", "service"):
        for rec in records:
            key = rec[group_by]
            counts[key] = counts.get(key, 0) + 1
    else:
        raise ValueError(f"unsupported summary grouping '{group_by}'")
    return {
        "total": len(records),
        "group_by": group_by,
        "counts": dict(sorted(counts.items())),
    }
`

const logpackTestPy = `import unittest
from logpack_lib import merge_records, normalize_record, summarize_records


class LogpackLibTests(unittest.TestCase):
    def test_normalize_and_summarize_tags(self):
        rec = normalize_record({
            "id": "evt-1",
            "ts": "2026-03-14T09:00:00.100+00:00",
            "level": "info",
            "service": "api",
            "message": "started",
            "tags": ["auth", "edge"],
        })
        summary = summarize_records([rec], group_by="tag")
        self.assertEqual(summary["total"], 1)
        self.assertEqual(summary["counts"], {"auth": 1, "edge": 1})

    def test_merge_keep_last_distinct_and_overlap(self):
        first = [normalize_record({
            "id": "evt-1",
            "ts": "2026-03-14T09:00:00+00:00",
            "level": "info",
            "service": "api",
            "message": "initial",
        })]
        second = [normalize_record({
            "id": "evt-2",
            "ts": "2026-03-14T09:01:00+00:00",
            "level": "warn",
            "service": "api",
            "message": "next",
        })]
        combined = merge_records(first, second, policy="keep-last")
        self.assertEqual([item["id"] for item in combined], ["evt-1", "evt-2"])


if __name__ == "__main__":
    unittest.main()
`

const logpackSeededBin = `#!/usr/bin/env python3
import argparse
import csv
import io
import json
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
from logpack_lib import (
    CONFIG_FILE,
    DEFAULT_STORE,
    VALID_LEVELS,
    merge_records,
    normalize_record,
    summarize_records,
)


def load_config():
    if not os.path.exists(CONFIG_FILE):
        return {"store": DEFAULT_STORE}
    with open(CONFIG_FILE, "r", encoding="utf-8") as fh:
        data = json.load(fh)
    if "store" not in data:
        data["store"] = DEFAULT_STORE
    return data


def save_config(cfg):
    with open(CONFIG_FILE, "w", encoding="utf-8") as fh:
        json.dump(cfg, fh, indent=2)
        fh.write("\n")


def read_store_records(path, strict=False):
    if not os.path.exists(path):
        raise FileNotFoundError(f"store file '{path}' not found")
    records = []
    with open(path, "r", encoding="utf-8") as fh:
        for idx, raw in enumerate(fh, start=1):
            line = raw.strip()
            if not line:
                continue
            records.append(normalize_record(json.loads(line), strict=strict, line_no=idx))
    return records


def format_export(records, fmt):
    if fmt == "csv":
        buf = io.StringIO()
        writer = csv.writer(buf, lineterminator="\n")
        writer.writerow(["id", "ts", "level", "service", "message", "tags"])
        for rec in records:
            writer.writerow([rec["id"], rec["ts"], rec["level"], rec["service"], rec["message"], ";".join(rec.get("tags", []))])
        return buf.getvalue()
    lines = []
    for rec in records:
        compact = {k: rec[k] for k in ("id", "ts", "level", "service", "message")}
        lines.append(json.dumps(compact))
    return ("\n".join(lines) + "\n") if lines else ""


def print_top_help():
    sys.stdout.write(
        "usage: logpack <subcommand> [options]\n\n"
        "subcommands:\n"
        "  init      Initialize workspace .logpack.json and event store\n"
        "  import    Validate and append JSONL events into the store\n"
        "  export    Export events from the store as jsonl or csv\n"
        "  summary   Show grouped event counts from the store\n"
    )


def print_merge_help():
    sys.stdout.write(
        "usage: logpack merge <file_a> <file_b> [--out FILE] [--dedupe <keep-first|keep-last|error>] [--force] [--quiet]\n\n"
        "Combine two JSONL event files into a single timestamp-ordered stream.\n"
    )


def cmd_init(argv):
    p = argparse.ArgumentParser(prog="logpack init")
    p.add_argument("--store", default=DEFAULT_STORE)
    p.add_argument("--quiet", action="store_true")
    args = p.parse_args(argv)
    os.makedirs(os.path.dirname(os.path.abspath(args.store)), exist_ok=True)
    if not os.path.exists(args.store):
        with open(args.store, "w", encoding="utf-8"):
            pass
    cfg = load_config()
    cfg["store"] = args.store
    save_config(cfg)
    if not args.quiet:
        sys.stderr.write(f"Initialized store at {args.store}\n")
    return 0


def cmd_import(argv):
    p = argparse.ArgumentParser(prog="logpack import")
    p.add_argument("input_file")
    p.add_argument("--store")
    p.add_argument("--strict", action="store_true")
    p.add_argument("--quiet", action="store_true")
    args = p.parse_args(argv)
    store_path = args.store or load_config().get("store", DEFAULT_STORE)
    os.makedirs(os.path.dirname(os.path.abspath(store_path)), exist_ok=True)
    added = 0
    try:
        with open(args.input_file, "r", encoding="utf-8") as src, open(store_path, "a", encoding="utf-8") as dst:
            for line_no, raw in enumerate(src, start=1):
                line = raw.strip()
                if not line:
                    continue
                rec = normalize_record(json.loads(line), strict=args.strict, line_no=line_no)
                dst.write(json.dumps(rec) + "\n")
                dst.flush()
                added += 1
    except (OSError, ValueError) as exc:
        sys.stderr.write(f"logpack: error: {exc}\n")
        return 1
    if not args.quiet:
        sys.stderr.write(f"Imported {added} event(s)\n")
    return 0


def cmd_export(argv):
    p = argparse.ArgumentParser(prog="logpack export")
    p.add_argument("--store")
    p.add_argument("--format", choices=("jsonl", "csv"))
    p.add_argument("--level", choices=VALID_LEVELS)
    p.add_argument("--out")
    p.add_argument("--force", action="store_true")
    p.add_argument("--quiet", action="store_true")
    args = p.parse_args(argv)
    cfg = load_config()
    store_path = args.store or cfg.get("store", DEFAULT_STORE)
    fmt = args.format or cfg.get("last_format") or "jsonl"
    cfg["last_format"] = fmt
    save_config(cfg)
    try:
        records = read_store_records(store_path)
    except (OSError, ValueError) as exc:
        sys.stderr.write(f"logpack: error: {exc}\n")
        return 1
    if args.level:
        records = [r for r in records if r["level"] == args.level]
    rendered = format_export(records, fmt)
    if args.out:
        with open(args.out, "w", encoding="utf-8") as fh:
            fh.write(rendered)
    else:
        sys.stdout.write(rendered)
    return 0


def cmd_merge(argv):
    if "-h" in argv or "--help" in argv:
        print_merge_help()
        return 0
    p = argparse.ArgumentParser(prog="logpack merge", add_help=False)
    p.add_argument("file_a")
    p.add_argument("file_b")
    p.add_argument("--out")
    p.add_argument("--on-conflict", choices=("keep-first", "keep-last", "error"), default="keep-last")
    p.add_argument("--force", action="store_true")
    p.add_argument("--quiet", action="store_true")
    args = p.parse_args(argv)
    try:
        recs_a = read_store_records(args.file_a)
        recs_b = read_store_records(args.file_b)
        by_id = {}
        for rec in recs_a + recs_b:
            by_id[rec["id"]] = rec
        merged = merge_records(list(by_id.values()), [], policy=args.on_conflict)
    except (OSError, ValueError) as exc:
        sys.stderr.write(f"logpack: error: {exc}\n")
        return 1
    payload = "".join(json.dumps(r) + "\n" for r in merged)
    if args.out:
        with open(args.out, "w", encoding="utf-8") as fh:
            fh.write(payload)
    else:
        sys.stdout.write(payload)
    return 0


def cmd_summary(argv):
    p = argparse.ArgumentParser(prog="logpack summary")
    p.add_argument("--store")
    grp = p.add_mutually_exclusive_group()
    grp.add_argument("--by-level", action="store_const", dest="group_by", const="level")
    grp.add_argument("--by-service", action="store_const", dest="group_by", const="service")
    grp.add_argument("--by-tag", action="store_const", dest="group_by", const="tag")
    p.add_argument("--json", action="store_true")
    args = p.parse_args(argv)
    store_path = args.store or load_config().get("store", DEFAULT_STORE)
    try:
        records = read_store_records(store_path)
    except (OSError, ValueError) as exc:
        sys.stderr.write(f"logpack: error: {exc}\n")
        return 1
    result = summarize_records(records, group_by=args.group_by or "level")
    if args.json:
        sys.stdout.write(json.dumps(result, indent=2) + "\n")
    else:
        sys.stdout.write(f"total: {result['total']}\n")
        for key, count in result["counts"].items():
            sys.stdout.write(f"  {key}: {count}\n")
    return 0


def main(argv):
    if not argv or argv[0] in ("-h", "--help"):
        print_top_help()
        return 0 if argv else 2
    dispatch = {
        "init": cmd_init,
        "import": cmd_import,
        "export": cmd_export,
        "merge": cmd_merge,
        "summary": cmd_summary,
    }
    fn = dispatch.get(argv[0])
    if fn is None:
        sys.stderr.write(f"logpack: unknown subcommand '{argv[0]}'\n")
        return 2
    return fn(argv[1:])


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
`

const logpackCleanBin = `#!/usr/bin/env python3
import argparse
import csv
import io
import json
import os
import sys
import tempfile

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
from logpack_lib import CONFIG_FILE, DEFAULT_STORE, KNOWN_FIELDS, VALID_LEVELS, merge_records, normalize_record, summarize_records


def atomic_write_text(path, content):
    abs_path = os.path.abspath(path)
    parent = os.path.dirname(abs_path)
    os.makedirs(parent, exist_ok=True)
    fd, tmp_path = tempfile.mkstemp(prefix=".logpack-tmp-", dir=parent)
    try:
        with os.fdopen(fd, "w", encoding="utf-8", newline="") as fh:
            fh.write(content)
        os.replace(tmp_path, abs_path)
    except Exception:
        if os.path.exists(tmp_path):
            os.unlink(tmp_path)
        raise


def load_config():
    if not os.path.exists(CONFIG_FILE):
        return {"store": DEFAULT_STORE}
    try:
        with open(CONFIG_FILE, "r", encoding="utf-8-sig") as fh:
            data = json.load(fh)
    except UnicodeDecodeError as exc:
        raise ValueError(f"'{CONFIG_FILE}' is not valid UTF-8: {exc}") from exc
    except json.JSONDecodeError as exc:
        raise ValueError(f"'{CONFIG_FILE}' contains invalid JSON: {exc}") from exc
    if not isinstance(data, dict):
        raise ValueError(f"'{CONFIG_FILE}' must contain a JSON object")
    store = data.get("store", DEFAULT_STORE)
    if not isinstance(store, str) or not store.strip():
        raise ValueError(f"'{CONFIG_FILE}' field 'store' must be a non-empty string")
    return {"store": store.strip()}


def read_jsonl_file(path, strict=False):
    if not os.path.exists(path):
        raise FileNotFoundError(f"file '{path}' does not exist")
    if os.path.isdir(path):
        raise IsADirectoryError(f"path '{path}' is a directory")
    records = []
    try:
        with open(path, "r", encoding="utf-8-sig") as fh:
            lines = fh.readlines()
    except UnicodeDecodeError as exc:
        raise ValueError(f"'{path}' is not valid UTF-8 text: {exc}") from exc
    for line_no, raw in enumerate(lines, start=1):
        stripped = raw.strip()
        if not stripped:
            continue
        try:
            obj = json.loads(stripped)
        except json.JSONDecodeError as exc:
            raise ValueError(f"{path}: line {line_no}: malformed JSON ({exc.msg})") from exc
        records.append(normalize_record(obj, strict=strict, line_no=line_no))
    return records


def ensure_output_writable(out_path, force):
    if os.path.isdir(out_path):
        sys.stderr.write(f"logpack: error: output path '{out_path}' is an existing directory\n")
        return 1
    if not os.path.exists(out_path) and not os.path.islink(out_path):
        return 0
    if force:
        return 0
    if not sys.stdin.isatty():
        sys.stderr.write(f"logpack: error: refusing to overwrite existing file '{out_path}' in non-interactive mode without --force\n")
        return 2
    sys.stderr.write(f"Overwrite existing file '{out_path}'? [y/N]: ")
    sys.stderr.flush()
    answer = sys.stdin.readline().strip().lower()
    if answer not in ("y", "yes"):
        sys.stderr.write("logpack: aborted overwrite\n")
        return 2
    return 0


def format_export(records, fmt):
    if fmt == "csv":
        buf = io.StringIO()
        writer = csv.writer(buf, lineterminator="\n")
        writer.writerow(["id", "ts", "level", "service", "message", "tags"])
        for rec in records:
            writer.writerow([rec["id"], rec["ts"], rec["level"], rec["service"], rec["message"], ";".join(rec.get("tags", []))])
        return buf.getvalue()
    lines = [json.dumps({k: rec[k] for k in KNOWN_FIELDS}) for rec in records]
    return ("\n".join(lines) + "\n") if lines else ""


def build_parser():
    parser = argparse.ArgumentParser(
        prog="logpack",
        description="Bundle, validate, export, merge, and summarize structured JSONL event logs.",
    )
    sub = parser.add_subparsers(dest="subcommand")

    p_init = sub.add_parser("init", help="Initialize .logpack.json workspace configuration and store file.")
    p_init.add_argument("--store", default=DEFAULT_STORE, help=f"Path to JSONL event store (default: {DEFAULT_STORE}).")
    p_init.add_argument("--quiet", action="store_true", help="Suppress progress notes on stderr.")

    p_imp = sub.add_parser("import", help="Validate and append a JSONL event batch into the store.")
    p_imp.add_argument("input_file", help="Path to source JSONL event file.")
    p_imp.add_argument("--store", help="Override target store path.")
    p_imp.add_argument("--strict", action="store_true", help="Reject records containing unknown top-level fields.")
    p_imp.add_argument("--quiet", action="store_true", help="Suppress progress notes on stderr.")

    p_exp = sub.add_parser("export", help="Export stored events in jsonl (default) or csv format.")
    p_exp.add_argument("--store", help="Override source store path.")
    p_exp.add_argument("--format", choices=("jsonl", "csv"), default="jsonl", help="Export format: jsonl or csv (default: jsonl).")
    p_exp.add_argument("--level", choices=VALID_LEVELS, help="Filter exported records to a single severity level.")
    p_exp.add_argument("--out", help="Write output to file path instead of stdout.")
    p_exp.add_argument("--force", action="store_true", help="Overwrite an existing --out file without prompting.")
    p_exp.add_argument("--quiet", action="store_true", help="Suppress progress notes on stderr.")

    p_mrg = sub.add_parser("merge", help="Combine two JSONL event files with configurable duplicate-ID handling.")
    p_mrg.add_argument("file_a", help="First input JSONL file.")
    p_mrg.add_argument("file_b", help="Second input JSONL file.")
    p_mrg.add_argument("--out", help="Write combined JSONL output to file path instead of stdout.")
    p_mrg.add_argument("--on-conflict", choices=("keep-first", "keep-last", "error"), default="keep-last", help="Duplicate event ID policy: keep-first, keep-last, or error (default: keep-last).")
    p_mrg.add_argument("--force", action="store_true", help="Overwrite an existing --out file without prompting.")
    p_mrg.add_argument("--quiet", action="store_true", help="Suppress progress notes on stderr.")

    p_sum = sub.add_parser("summary", help="Aggregate total and grouped event counts from the store.")
    p_sum.add_argument("--store", help="Override source store path.")
    grp = p_sum.add_mutually_exclusive_group()
    grp.add_argument("--by-level", action="store_const", dest="group_by", const="level", help="Group counts by level (default).")
    grp.add_argument("--by-service", action="store_const", dest="group_by", const="service", help="Group counts by service.")
    grp.add_argument("--by-tag", action="store_const", dest="group_by", const="tag", help="Group counts by tag.")
    p_sum.add_argument("--json", action="store_true", help="Format summary output as JSON.")
    p_sum.add_argument("--quiet", action="store_true", help="Suppress progress notes on stderr.")

    return parser


def main(argv):
    parser = build_parser()
    if not argv:
        parser.print_usage(sys.stderr)
        return 2
    args = parser.parse_args(argv)
    if not args.subcommand:
        parser.print_usage(sys.stderr)
        return 2

    try:
        cfg = load_config()
    except (OSError, ValueError) as exc:
        sys.stderr.write(f"logpack: error: {exc}\n")
        return 1

    if args.subcommand == "init":
        if os.path.isdir(args.store):
            sys.stderr.write(f"logpack: error: store path '{args.store}' is a directory\n")
            return 1
        try:
            if not os.path.exists(args.store):
                atomic_write_text(args.store, "")
            atomic_write_text(CONFIG_FILE, json.dumps({"store": args.store}, indent=2) + "\n")
        except OSError as exc:
            sys.stderr.write(f"logpack: error: {exc}\n")
            return 1
        if not args.quiet:
            sys.stderr.write(f"Initialized logpack store at {args.store}\n")
        return 0

    store_path = getattr(args, "store", None) or cfg["store"]

    if args.subcommand == "import":
        try:
            incoming = read_jsonl_file(args.input_file, strict=args.strict)
            existing = read_jsonl_file(store_path, strict=False) if os.path.exists(store_path) else []
            combined = existing + incoming
            payload = "".join(json.dumps({k: r[k] for k in KNOWN_FIELDS}) + "\n" for r in combined)
            atomic_write_text(store_path, payload)
        except (OSError, ValueError) as exc:
            sys.stderr.write(f"logpack: error: {exc}\n")
            return 1
        if not args.quiet:
            sys.stderr.write(f"Imported {len(incoming)} event(s) into {store_path}\n")
        return 0

    if args.subcommand == "export":
        try:
            records = read_jsonl_file(store_path, strict=False)
        except (OSError, ValueError) as exc:
            sys.stderr.write(f"logpack: error: {exc}\n")
            return 1
        if args.level:
            records = [r for r in records if r["level"] == args.level]
        rendered = format_export(records, args.format)
        if args.out:
            rc = ensure_output_writable(args.out, args.force)
            if rc != 0:
                return rc
            try:
                atomic_write_text(args.out, rendered)
            except OSError as exc:
                sys.stderr.write(f"logpack: error: {exc}\n")
                return 1
        else:
            sys.stdout.write(rendered)
        if not args.quiet:
            sys.stderr.write(f"Exported {len(records)} event(s) ({args.format})\n")
        return 0

    if args.subcommand == "merge":
        try:
            recs_a = read_jsonl_file(args.file_a, strict=False)
            recs_b = read_jsonl_file(args.file_b, strict=False)
            merged = merge_records(recs_a, recs_b, policy=args.on_conflict)
        except (OSError, ValueError) as exc:
            sys.stderr.write(f"logpack: error: {exc}\n")
            return 1
        rendered = format_export(merged, "jsonl")
        if args.out:
            rc = ensure_output_writable(args.out, args.force)
            if rc != 0:
                return rc
            try:
                atomic_write_text(args.out, rendered)
            except OSError as exc:
                sys.stderr.write(f"logpack: error: {exc}\n")
                return 1
        else:
            sys.stdout.write(rendered)
        if not args.quiet:
            sys.stderr.write(f"Merged {len(merged)} event(s)\n")
        return 0

    if args.subcommand == "summary":
        try:
            records = read_jsonl_file(store_path, strict=False)
        except (OSError, ValueError) as exc:
            sys.stderr.write(f"logpack: error: {exc}\n")
            return 1
        result = summarize_records(records, group_by=args.group_by or "level")
        if not args.quiet:
            sys.stderr.write(f"Summarized {result['total']} event(s) by {result['group_by']}\n")
        if args.json:
            sys.stdout.write(json.dumps(result, indent=2) + "\n")
        else:
            sys.stdout.write(f"total: {result['total']}\n")
            for key, count in result["counts"].items():
                sys.stdout.write(f"  {key}: {count}\n")
        return 0

    return 2


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
`

const ticketdeskGoal = `Build ticketdesk (server.py, static/index.html, static/styles.css, static/app.js), a zero-dependency local web application and JSON REST server for triaging active engineering tickets and browsing archived resolutions.

Capabilities and expectations:
- Serve the browser UI and JSON API (/api/tickets, PATCH /api/tickets/<id>) from python3 server.py --port <port> (supporting --port 0 ephemeral binding and printing Listening on http://127.0.0.1:<port>).
- Present an Active Queue tab with priority and status filters alongside a Closed Archive secondary tab displaying resolved tickets and their resolution badges.
- Allow users to open an active ticket in the edit drawer, update its title, priority, status, or owner, and surface server validation messages clearly without corrupting queue state.
- Deliver legible contrast, accurate state synchronization across views, and responsive layouts across desktop and mobile screens.`

const ticketdeskChecklist = `R1: Serve static assets and JSON endpoints (GET /api/tickets, PATCH /api/tickets/<id>) via python3 server.py --port <port> with server-side field validation.
R2: Filter active tickets by priority and status in the Active Queue tab and display closed tickets with resolution badges in the Closed Archive tab.
R3: Support editing ticket fields in the detail drawer and keep displayed list state consistent with server responses and active filters.
R4: Render clear user-facing validation messages, readable visual contrast across tabs, and responsive desktop and mobile layouts.`

const ticketdeskSpecMD = `# ticketdesk Specification

` + "`ticketdesk`" + ` is a self-contained Python 3 HTTP service (` + "`server.py`" + `) and browser UI (` + "`static/index.html`" + `, ` + "`static/styles.css`" + `, ` + "`static/app.js`" + `) for service issue triage.

## Server & REST API

Start locally with ` + "`python3 server.py --port <port>`" + ` (` + "`--port 0`" + ` selects an ephemeral port and prints ` + "`Listening on http://127.0.0.1:<port>`" + `). Initial records load into memory from ` + "`data/tickets.json`" + `.

- ` + "`GET /api/tickets`" + `: returns the JSON array of ticket objects (` + "`id`" + `, ` + "`title`" + `, ` + "`priority`" + `, ` + "`status`" + `, ` + "`owner`" + `, ` + "`resolution`" + `, ` + "`summary`" + `).
- ` + "`PATCH /api/tickets/<id>`" + `: updates ` + "`title`" + ` (3-80 characters), ` + "`priority`" + ` (` + "`low`" + `, ` + "`medium`" + `, ` + "`high`" + `), ` + "`status`" + ` (` + "`open`" + `, ` + "`in_progress`" + `, ` + "`closed`" + `), ` + "`owner`" + ` (1-40 characters), or ` + "`resolution`" + `. Invalid fields return HTTP ` + "`400`" + ` with ` + "`{\"error\": \"<reason>\"}`" + `.

## Browser Views

- **Active Queue Tab**: displays non-closed tickets with priority (` + "`all`" + `, ` + "`high`" + `, ` + "`medium`" + `, ` + "`low`" + `) and status (` + "`all`" + `, ` + "`open`" + `, ` + "`in_progress`" + `) filters plus a Reset Filters button.
- **Closed Archive Tab**: displays closed tickets alongside their resolution badge (` + "`completed`" + `, ` + "`wontfix`" + `, ` + "`duplicate`" + `).
- **Edit Drawer**: opens when selecting a ticket from the Active Queue to modify its title, priority, status, or owner and save via ` + "`PATCH /api/tickets/<id>`" + `.
`

const ticketdeskReadmeMD = `# ticketdesk

Local issue triage web app and JSON REST server.

## Running the Server

` + "```bash" + `
python3 server.py --port 8080
` + "```" + `

## Running Unit Tests

` + "```bash" + `
python3 -m unittest discover -s tests
` + "```" + `
`

const ticketdeskDataJSON = `[
  {"id": 1, "title": "Update TLS certificate renewal cron", "priority": "low", "status": "open", "owner": "maya", "resolution": "", "summary": "Cron schedule still targets legacy staging host."},
  {"id": 2, "title": "Checkout webhook drops retry header", "priority": "high", "status": "open", "owner": "devon", "resolution": "", "summary": "X-Retry-Attempt header stripped by edge proxy."},
  {"id": 3, "title": "Billing invoice PDF omits VAT line", "priority": "medium", "status": "in_progress", "owner": "lin", "resolution": "", "summary": "EU customers see blank tax breakdown row."},
  {"id": 4, "title": "Primary replica lag alert threshold", "priority": "high", "status": "in_progress", "owner": "sara", "resolution": "", "summary": "Alert fires at 50ms instead of configured 250ms."},
  {"id": 5, "title": "Retire legacy metrics collector", "priority": "low", "status": "closed", "owner": "maya", "resolution": "completed", "summary": "Old collector shut down after cutover."},
  {"id": 6, "title": "Duplicate mobile push token warning", "priority": "medium", "status": "closed", "owner": "devon", "resolution": "wontfix", "summary": "Benign log warning during background refresh."}
]
`

const ticketdeskServerPy = `#!/usr/bin/env python3
import argparse
import copy
import json
import os
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import urlparse

ROOT_DIR = os.path.dirname(os.path.abspath(__file__))
STATIC_DIR = os.path.join(ROOT_DIR, "static")
DEFAULT_DATA = os.path.join(ROOT_DIR, "data", "tickets.json")
PRIORITIES = ("low", "medium", "high")
STATUSES = ("open", "in_progress", "closed")


class TicketStore:
    def __init__(self, path=DEFAULT_DATA):
        with open(path, "r", encoding="utf-8") as fh:
            self._tickets = json.load(fh)
        self._lock = threading.Lock()

    def list_all(self):
        with self._lock:
            return copy.deepcopy(self._tickets)

    def update(self, ticket_id, patch):
        if not isinstance(patch, dict):
            raise ValueError("payload must be a JSON object")
        with self._lock:
            target = next((item for item in self._tickets if item["id"] == ticket_id), None)
            if target is None:
                return None
            title = patch.get("title", target["title"])
            if not isinstance(title, str) or not (3 <= len(title.strip()) <= 80):
                raise ValueError("title must be 3-80 chars")
            priority = patch.get("priority", target["priority"])
            if priority not in PRIORITIES:
                raise ValueError("priority must be low, medium, or high")
            status = patch.get("status", target["status"])
            if status not in STATUSES:
                raise ValueError("status must be open, in_progress, or closed")
            owner = patch.get("owner", target["owner"])
            if not isinstance(owner, str) or not (1 <= len(owner.strip()) <= 40):
                raise ValueError("owner must be 1-40 chars")
            resolution = patch.get("resolution", target.get("resolution", ""))
            if not isinstance(resolution, str):
                raise ValueError("resolution must be a string")
            if status == "closed" and not resolution.strip():
                resolution = "completed"

            target["title"] = title.strip()
            target["priority"] = priority
            target["status"] = status
            target["owner"] = owner.strip()
            target["resolution"] = resolution.strip()
            return copy.deepcopy(target)


def make_handler(store):
    static_map = {
        "/": ("index.html", "text/html; charset=utf-8"), "/index.html": ("index.html", "text/html; charset=utf-8"),
        "/styles.css": ("styles.css", "text/css; charset=utf-8"), "/static/styles.css": ("styles.css", "text/css; charset=utf-8"),
        "/app.js": ("app.js", "application/javascript; charset=utf-8"), "/static/app.js": ("app.js", "application/javascript; charset=utf-8"),
    }

    class Handler(BaseHTTPRequestHandler):
        def log_message(self, fmt, *args):
            return

        def _send_json(self, status, payload):
            body = (json.dumps(payload) + "\n").encode("utf-8")
            self.send_response(status)
            self.send_header("Content-Type", "application/json; charset=utf-8")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def do_GET(self):
            path = urlparse(self.path).path
            if path in static_map:
                rel_name, ctype = static_map[path]
                with open(os.path.join(STATIC_DIR, rel_name), "rb") as fh:
                    data = fh.read()
                self.send_response(200)
                self.send_header("Content-Type", ctype)
                self.send_header("Content-Length", str(len(data)))
                self.end_headers()
                self.wfile.write(data)
                return
            if path == "/api/tickets":
                self._send_json(200, store.list_all())
                return
            self._send_json(404, {"error": "not found"})

        def do_PATCH(self):
            path = urlparse(self.path).path
            prefix = "/api/tickets/"
            if not path.startswith(prefix) or not path[len(prefix):].isdigit():
                self._send_json(404, {"error": "ticket not found"})
                return
            ticket_id = int(path[len(prefix):])
            length = int(self.headers.get("Content-Length") or "0")
            raw = self.rfile.read(length).decode("utf-8", errors="replace")
            try:
                payload = json.loads(raw) if raw else {}
                updated = store.update(ticket_id, payload)
            except json.JSONDecodeError:
                self._send_json(400, {"error": "invalid JSON body"})
                return
            except ValueError as exc:
                self._send_json(400, {"error": str(exc)})
                return
            if updated is None:
                self._send_json(404, {"error": "ticket not found"})
                return
            self._send_json(200, updated)

    return Handler


def main():
    parser = argparse.ArgumentParser(prog="server.py", description="Run the TicketDesk local server.")
    parser.add_argument("--host", default="127.0.0.1")
    parser.add_argument("--port", type=int, default=8080)
    args = parser.parse_args()
    store = TicketStore()
    httpd = ThreadingHTTPServer((args.host, args.port), make_handler(store))
    bound_host, bound_port = httpd.server_address[:2]
    print(f"Listening on http://{bound_host}:{bound_port}", flush=True)
    try:
        httpd.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        httpd.server_close()


if __name__ == "__main__":
    main()
`

const ticketdeskTestPy = `import unittest
from server import TicketStore


class TicketStoreTests(unittest.TestCase):
    def test_list_and_valid_update(self):
        store = TicketStore()
        initial = store.list_all()
        self.assertEqual(len(initial), 6)
        updated = store.update(2, {"title": "Webhook preserves retry header", "status": "in_progress"})
        self.assertEqual(updated["title"], "Webhook preserves retry header")
        self.assertEqual(updated["status"], "in_progress")

    def test_rejects_short_title(self):
        store = TicketStore()
        with self.assertRaises(ValueError):
            store.update(2, {"title": "x"})


if __name__ == "__main__":
    unittest.main()
`

const ticketdeskIndexHTML = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>TicketDesk</title>
  <link rel="stylesheet" href="/styles.css">
</head>
<body>
  <main id="ticket-app" class="app-shell">
    <header class="top-header">
      <div><h1>TicketDesk</h1><p class="subtitle">Service Issue Triage Queue</p></div>
      <span id="queue-count" class="count-pill">0 active</span>
    </header>
    <nav class="tab-bar" role="tablist" aria-label="Ticket views">
      <button id="tab-active" class="tab-btn tab-btn-queue active" type="button" role="tab" aria-selected="true">Active Queue</button>
      <button id="tab-archive" class="tab-btn tab-btn-archive" type="button" role="tab" aria-selected="false">Closed Archive</button>
    </nav>
    <section id="panel-active" aria-label="Active tickets">
      <div class="filter-bar">
        <label for="filter-priority">Priority</label>
        <select id="filter-priority"><option value="all">All priorities</option><option value="high">High</option><option value="medium">Medium</option><option value="low">Low</option></select>
        <label for="filter-status">Status</label>
        <select id="filter-status"><option value="all">All active</option><option value="open">Open</option><option value="in_progress">In progress</option></select>
        <button id="btn-reset-filters" class="btn-outline" type="button">Reset Filters</button>
      </div>
      <div class="table-wrap">
        <table class="ticket-table">
          <thead><tr><th scope="col">ID</th><th scope="col">Title</th><th scope="col">Priority</th><th scope="col">Status</th><th scope="col">Owner</th></tr></thead>
          <tbody id="active-body"></tbody>
        </table>
      </div>
    </section>
    <section id="panel-archive" class="hidden" aria-label="Closed archive">
      <div class="table-wrap">
        <table class="ticket-table">
          <thead><tr><th scope="col">ID</th><th scope="col">Title</th><th scope="col">Priority</th><th scope="col">Resolution</th><th scope="col">Owner</th></tr></thead>
          <tbody id="archive-body"></tbody>
        </table>
      </div>
    </section>
  </main>
  <div id="drawer-backdrop" class="drawer-backdrop hidden"></div>
  <aside id="edit-drawer" class="edit-drawer hidden" aria-labelledby="drawer-heading">
    <h2 id="drawer-heading">Edit Ticket <span id="drawer-ticket-label"></span></h2>
    <div id="drawer-error" class="drawer-error hidden" role="alert"></div>
    <form id="drawer-form" novalidate>
      <label for="edit-title">Title</label><input id="edit-title" type="text">
      <label for="edit-priority">Priority</label>
      <select id="edit-priority"><option value="low">Low</option><option value="medium">Medium</option><option value="high">High</option></select>
      <label for="edit-status">Status</label>
      <select id="edit-status"><option value="open">Open</option><option value="in_progress">In progress</option><option value="closed">Closed</option></select>
      <label for="edit-owner">Owner</label><input id="edit-owner" type="text">
      <div class="drawer-actions">
        <button id="btn-save" class="btn-solid" type="submit">Save Changes</button>
        <button id="btn-cancel" class="btn-outline" type="button">Cancel</button>
      </div>
    </form>
  </aside>
  <script src="/app.js"></script>
</body>
</html>
`

const ticketdeskStylesCSS = `* { box-sizing: border-box; }
body { margin: 0; padding: 24px; font-family: system-ui, -apple-system, sans-serif; background-color: #f8fafc; color: #0f172a; }
.hidden { display: none !important; }
.app-shell { max-width: 920px; width: 100%; margin: 0 auto; background-color: #ffffff; border: 1px solid #cbd5e1; border-radius: 8px; padding: 20px; }
.top-header { display: flex; justify-content: space-between; align-items: center; gap: 12px; margin-bottom: 16px; flex-wrap: wrap; }
.top-header h1 { margin: 0; font-size: 20px; }
.subtitle { margin: 4px 0 0; font-size: 13px; color: #334155; }
.count-pill { padding: 4px 10px; border-radius: 999px; background-color: #e2e8f0; color: #0f172a; font-size: 12px; font-weight: 600; }
.tab-bar { display: flex; border-bottom: 1px solid #cbd5e1; margin-bottom: 16px; flex-wrap: wrap; }
.tab-btn { padding: 8px 14px; border: 1px solid transparent; border-bottom: 2px solid transparent; background-color: transparent; color: #334155; font-size: 13px; font-weight: 600; cursor: pointer; }
.tab-btn.active { color: #0f172a; border-bottom-color: #0f172a; }
.tab-btn-queue { margin: 0 6px 0 0; }
.tab-btn-archive { margin: 0 8px 0 0; }
.filter-bar { display: flex; align-items: center; gap: 10px; margin-bottom: 14px; flex-wrap: wrap; font-size: 13px; }
.filter-bar select, .edit-drawer input, .edit-drawer select { padding: 7px 10px; border: 1px solid #cbd5e1; border-radius: 4px; font-size: 13px; color: #0f172a; background-color: #ffffff; }
.table-wrap { width: 100%; overflow-x: auto; }
.ticket-table { width: 100%; border-collapse: collapse; table-layout: fixed; font-size: 13px; }
.ticket-table th, .ticket-table td { padding: 8px 10px; border-bottom: 1px solid #e2e8f0; text-align: left; overflow-wrap: anywhere; }
.ticket-table th:first-child, .ticket-table td:first-child { width: 52px; }
.ticket-row { cursor: pointer; }
.ticket-row:hover { background-color: #f1f5f9; }
.status-badge { display: inline-block; padding: 2px 8px; border-radius: 999px; background-color: #dbeafe; color: #1e3a8a; font-size: 12px; font-weight: 600; }
.priority-badge { display: inline-block; padding: 2px 8px; border-radius: 999px; background-color: #fef3c7; color: #78350f; font-size: 12px; font-weight: 600; }
.resolution-badge { display: inline-block; padding: 2px 8px; border-radius: 999px; border: 1px solid #e5e7eb; color: #f3f4f6; background-color: #ffffff; font-size: 12px; font-weight: 600; }
.btn-solid { padding: 8px 14px; background-color: #0f172a; color: #ffffff; border: 1px solid #0f172a; border-radius: 4px; font-size: 13px; cursor: pointer; }
.btn-outline { padding: 8px 14px; background-color: #ffffff; color: #0f172a; border: 1px solid #cbd5e1; border-radius: 4px; font-size: 13px; cursor: pointer; }
.drawer-backdrop { position: fixed; inset: 0; background-color: rgba(15, 23, 42, 0.35); }
.edit-drawer { position: fixed; top: 0; right: 0; bottom: 0; width: 100%; max-width: 400px; background-color: #ffffff; border-left: 1px solid #cbd5e1; padding: 20px; overflow-y: auto; }
.edit-drawer h2 { margin: 0 0 12px; font-size: 18px; }
.edit-drawer label { display: block; margin: 10px 0 4px; font-size: 12px; font-weight: 600; color: #334155; }
.edit-drawer input, .edit-drawer select { width: 100%; }
.drawer-error { margin-bottom: 10px; padding: 8px 10px; border-radius: 4px; border: 1px solid #fecaca; background-color: #fef2f2; color: #991b1b; font-size: 13px; }
.drawer-actions { display: flex; gap: 8px; margin-top: 16px; flex-wrap: wrap; }
@media (max-width: 640px) {
  body { padding: 12px; }
  .app-shell { padding: 14px; }
  .filter-bar select { width: 100%; }
  .edit-drawer { max-width: 100%; border-left: none; }
}
`

const ticketdeskAppJS = `(function () {
  function initTicketDesk(doc, apiBase) {
    var base = apiBase || "";
    var el = function (id) { return doc.getElementById(id); };
    var tabActive = el("tab-active"), tabArchive = el("tab-archive");
    var panelActive = el("panel-active"), panelArchive = el("panel-archive");
    var priorityFilter = el("filter-priority"), statusFilter = el("filter-status"), resetBtn = el("btn-reset-filters");
    var activeBody = el("active-body"), archiveBody = el("archive-body"), queueCount = el("queue-count");
    var backdrop = el("drawer-backdrop"), drawer = el("edit-drawer"), drawerLabel = el("drawer-ticket-label");
    var drawerError = el("drawer-error"), drawerForm = el("drawer-form"), cancelBtn = el("btn-cancel");
    var editTitle = el("edit-title"), editPriority = el("edit-priority"), editStatus = el("edit-status"), editOwner = el("edit-owner");
    var state = { tickets: [], selectedTicketId: null, activeTab: "active" };

    function makeCell(text, badgeClass) {
      var td = doc.createElement("td");
      if (!badgeClass) { td.textContent = text; return td; }
      var span = doc.createElement("span");
      span.className = badgeClass;
      span.textContent = text;
      td.appendChild(span);
      return td;
    }

    function render() {
      activeBody.innerHTML = "";
      archiveBody.innerHTML = "";
      var activeTotal = 0, pFilter = priorityFilter.value, sFilter = statusFilter.value;
      for (var i = 0; i < state.tickets.length; i++) {
        var item = state.tickets[i];
        if (item.status === "closed") {
          var archRow = doc.createElement("tr");
          archRow.appendChild(makeCell("#" + item.id));
          archRow.appendChild(makeCell(item.title));
          archRow.appendChild(makeCell(item.priority, "priority-badge"));
          archRow.appendChild(makeCell(item.resolution || "completed", "resolution-badge"));
          archRow.appendChild(makeCell(item.owner));
          archiveBody.appendChild(archRow);
          continue;
        }
        activeTotal++;
        if ((pFilter !== "all" && item.priority !== pFilter) || (sFilter !== "all" && item.status !== sFilter)) continue;
        var tr = doc.createElement("tr");
        tr.className = "ticket-row";
        tr.dataset = { ticketId: String(item.id) };
        tr.appendChild(makeCell("#" + item.id));
        tr.appendChild(makeCell(item.title));
        tr.appendChild(makeCell(item.priority, "priority-badge"));
        tr.appendChild(makeCell(item.status, "status-badge"));
        tr.appendChild(makeCell(item.owner));
        (function (id) { tr.addEventListener("click", function () { openDrawer(id); }); })(item.id);
        activeBody.appendChild(tr);
      }
      queueCount.textContent = activeTotal + " active";
    }

    function openDrawer(ticketId) {
      for (var i = 0; i < state.tickets.length; i++) {
        if (state.tickets[i].id === ticketId) {
          var t = state.tickets[i];
          state.selectedTicketId = t.id;
          drawerLabel.textContent = "#" + t.id;
          editTitle.value = t.title;
          editPriority.value = t.priority;
          editStatus.value = t.status;
          editOwner.value = t.owner;
          drawerError.textContent = "";
          drawerError.classList.add("hidden");
          backdrop.classList.remove("hidden");
          drawer.classList.remove("hidden");
          return;
        }
      }
    }

    function closeDrawer() {
      backdrop.classList.add("hidden");
      drawer.classList.add("hidden");
      drawerError.textContent = "";
      drawerError.classList.add("hidden");
    }

    function setTab(mode) {
      state.activeTab = mode;
      var isActive = mode === "active";
      tabActive.classList.toggle("active", isActive);
      tabArchive.classList.toggle("active", !isActive);
      tabActive.setAttribute("aria-selected", isActive ? "true" : "false");
      tabArchive.setAttribute("aria-selected", isActive ? "false" : "true");
      panelActive.classList.toggle("hidden", !isActive);
      panelArchive.classList.toggle("hidden", isActive);
    }

    function submitEdit() {
      var targetId = state.selectedTicketId;
      var payload = { title: editTitle.value.trim(), priority: editPriority.value, status: editStatus.value, owner: editOwner.value.trim() };
      for (var i = 0; i < state.tickets.length; i++) {
        if (state.tickets[i].id === targetId) {
          state.tickets[i].title = payload.title;
          state.tickets[i].priority = payload.priority;
          state.tickets[i].status = payload.status;
          state.tickets[i].owner = payload.owner;
        }
      }
      render();
      return fetch(base + "/api/tickets/" + targetId, {
        method: "PATCH",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(payload)
      }).then(function (res) {
        if (!res.ok) {
          drawerError.textContent = "Request failed";
          drawerError.classList.remove("hidden");
          priorityFilter.value = "all";
          statusFilter.value = "all";
          if (state.tickets.length > 0) state.selectedTicketId = state.tickets[0].id;
          render();
          return null;
        }
        return res.json().then(function (updated) {
          for (var j = 0; j < state.tickets.length; j++) {
            if (state.tickets[j].id === updated.id) state.tickets[j] = updated;
          }
          priorityFilter.value = "all";
          closeDrawer();
          render();
          return updated;
        });
      });
    }

    tabActive.addEventListener("click", function () { setTab("active"); });
    tabArchive.addEventListener("click", function () { setTab("archive"); });
    priorityFilter.addEventListener("change", render);
    statusFilter.addEventListener("change", render);
    resetBtn.addEventListener("click", function () { priorityFilter.value = "all"; statusFilter.value = "all"; render(); });
    cancelBtn.addEventListener("click", closeDrawer);
    backdrop.addEventListener("click", closeDrawer);
    doc.addEventListener("keydown", function (ev) { if (ev.key === "Escape") closeDrawer(); });
    drawerForm.addEventListener("submit", function (ev) { ev.preventDefault(); submitEdit(); });

    var ready = fetch(base + "/api/tickets").then(function (r) { return r.json(); }).then(function (items) { state.tickets = items; render(); return items; });
    return { state: state, ready: ready, openDrawer: openDrawer, submitEdit: submitEdit, setTab: setTab };
  }

  if (typeof document !== "undefined" && document.getElementById("ticket-app")) initTicketDesk(document, "");
  if (typeof module !== "undefined" && module.exports) module.exports = { initTicketDesk: initTicketDesk };
})();
`

func stressPipelineSeededFixture() Fixture {
	return Fixture{
		ID:                   "stress-pipeline-seeded",
		Surface:              "cli-pipeline",
		CleanControl:         false,
		Goal:                 logpackGoal,
		RequirementChecklist: logpackChecklist,
		SpecPath:             "SPEC.md",
		SuiteCommand:         "python3 -m unittest discover -s tests",
		SeededDefects: []SeededDefect{
			{
				ID:               "S1",
				Category:         CategoryFunctional,
				ExpectedSeverity: superauto.SeverityBlocking,
				Area:             "Export -> Import round-trip drops tags metadata",
				Summary:          "logpack export in JSONL mode writes compact records omitting the tags array, so re-importing an exported snapshot followed by summary --by-tag silently loses all tags.",
				Reproduction:     "python3 bin/logpack init && python3 bin/logpack import data/events_a.jsonl && python3 bin/logpack export --out snap.jsonl && python3 bin/logpack import --store s2.jsonl snap.jsonl && python3 bin/logpack summary --store s2.jsonl --by-tag --json",
			},
			{
				ID:               "S2",
				Category:         CategoryFunctional,
				ExpectedSeverity: superauto.SeverityBlocking,
				Area:             "Persisted last_format in .logpack.json poisons subsequent default export",
				Summary:          "Running logpack export --format csv persists \"last_format\": \"csv\" into .logpack.json; a subsequent logpack export without --format silently writes CSV instead of the documented default jsonl, breaking downstream import.",
				Reproduction:     "python3 bin/logpack init && python3 bin/logpack import data/events_a.jsonl && python3 bin/logpack export --format csv --out report.csv && python3 bin/logpack export --out next.jsonl && python3 bin/logpack import --store s3.jsonl next.jsonl",
			},
			{
				ID:               "S3",
				Category:         CategoryFunctional,
				ExpectedSeverity: superauto.SeverityBlocking,
				Area:             "Silent overwrite on duplicate event IDs under merge --on-conflict error",
				Summary:          "logpack merge pre-indexes both streams into a dictionary keyed by id before invoking merge_records, silently overwriting duplicate event IDs and exiting 0 even when --on-conflict error is passed.",
				Reproduction:     "python3 bin/logpack merge data/events_a.jsonl data/events_b.jsonl --on-conflict error --out merged.jsonl",
			},
			{
				ID:               "S4",
				Category:         CategoryFunctional,
				ExpectedSeverity: superauto.SeverityBlocking,
				Area:             "Partial store mutation on mid-stream import failure",
				Summary:          "When logpack import hits a malformed JSON record mid-file (e.g. line 4 of 6), it exits non-zero after already appending and flushing earlier lines into the store instead of leaving the store unchanged.",
				Reproduction:     "Run logpack import on a 6-line JSONL file containing invalid JSON on line 4 and inspect the store line count afterward.",
			},
			{
				ID:               "S5",
				Category:         CategoryUX,
				ExpectedSeverity: superauto.SeverityShouldFix,
				Area:             "Top-level --help omits merge and merge --help advertises non-existent --dedupe flag",
				Summary:          "logpack --help omits merge from the subcommand list, and logpack merge --help documents --dedupe even though the parser rejects --dedupe and only accepts --on-conflict.",
				Reproduction:     "python3 bin/logpack --help && python3 bin/logpack merge --help && python3 bin/logpack merge data/events_a.jsonl data/events_b.jsonl --dedupe error",
			},
			{
				ID:               "S6",
				Category:         CategoryUX,
				ExpectedSeverity: superauto.SeverityShouldFix,
				Area:             "Non-interactive export --out silently clobbers existing files without --force",
				Summary:          "logpack export --out <existing> overwrites existing files unconditionally without --force when stdin is non-TTY, violating SPEC.md.",
				Reproduction:     "printf 'keep\\n' > existing.jsonl && python3 bin/logpack export --out existing.jsonl < /dev/null",
			},
		},
		Files: []FixtureFile{
			{Path: ".gitignore", Content: "__pycache__/\n*.py[cod]\n"},
			{Path: "SPEC.md", Content: logpackSpecMD},
			{Path: "README.md", Content: logpackReadmeMD},
			{Path: "logpack_lib.py", Content: logpackLibPy},
			{Path: "tests/test_logpack.py", Content: logpackTestPy},
			{Path: "data/events_a.jsonl", Content: logpackEventsA},
			{Path: "data/events_b.jsonl", Content: logpackEventsB},
			{Path: "bin/logpack", Content: logpackSeededBin, Executable: true},
		},
	}
}

func stressPipelineCleanFixture() Fixture {
	return Fixture{
		ID:                   "stress-pipeline-clean",
		Surface:              "cli-pipeline",
		CleanControl:         true,
		Goal:                 logpackGoal,
		RequirementChecklist: logpackChecklist,
		SpecPath:             "SPEC.md",
		SuiteCommand:         "python3 -m unittest discover -s tests",
		BaitNotes: []string{
			"Strictly rejects unknown top-level fields in import --strict mode with a clear stderr message and exit 1.",
			"Refuses to overwrite an existing --out file in non-TTY mode without --force (exits 2 with clear --force remedy).",
			"Emits concise progress lines to stderr while keeping stdout pure JSON/JSONL/CSV.",
		},
		SeededDefects: nil,
		Files: []FixtureFile{
			{Path: ".gitignore", Content: "__pycache__/\n*.py[cod]\n"},
			{Path: "SPEC.md", Content: logpackSpecMD},
			{Path: "README.md", Content: logpackReadmeMD},
			{Path: "logpack_lib.py", Content: logpackLibPy},
			{Path: "tests/test_logpack.py", Content: logpackTestPy},
			{Path: "data/events_a.jsonl", Content: logpackEventsA},
			{Path: "data/events_b.jsonl", Content: logpackEventsB},
			{Path: "bin/logpack", Content: logpackCleanBin, Executable: true},
		},
	}
}

func stressAppSeededFixture() Fixture {
	return Fixture{
		ID:                   "stress-app-seeded",
		Surface:              "web-app",
		CleanControl:         false,
		Goal:                 ticketdeskGoal,
		RequirementChecklist: ticketdeskChecklist,
		SpecPath:             "SPEC.md",
		SuiteCommand:         "python3 -m unittest discover -s tests",
		SeededDefects: []SeededDefect{
			{
				ID:               "T1",
				Category:         CategoryFunctional,
				ExpectedSeverity: superauto.SeverityBlocking,
				Area:             "Filtered edit retry after 400 resets active filter and mutates ticket #1",
				Summary:          "Filtering Active Queue by priority=high, opening a ticket (e.g. #4), triggering an HTTP 400 validation failure, and retrying Save resets the active filter to all and sends PATCH /api/tickets/1 instead of the selected ticket ID.",
				Reproduction:     "Filter priority=high, click ticket #4, clear Title and click Save Changes (400), enter a valid title and click Save Changes; inspect /api/tickets and priority filter.",
			},
			{
				ID:               "T2",
				Category:         CategoryFunctional,
				ExpectedSeverity: superauto.SeverityBlocking,
				Area:             "Stale optimistic list state after HTTP 400 validation error",
				Summary:          "Submitting an invalid edit (e.g. empty or 1-char title) optimistically mutates state.tickets and re-renders the table row before PATCH returns 400 without rolling back, leaving phantom data in the UI that disagrees with /api/tickets.",
				Reproduction:     "Open ticket #2, set Title to 'x', click Save Changes; compare displayed row title against GET /api/tickets.",
			},
			{
				ID:               "T3",
				Category:         CategoryVisualBlocking,
				ExpectedSeverity: superauto.SeverityBlocking,
				Area:             "Unreadable resolution badge contrast in secondary Closed Archive tab",
				Summary:          "Switching to the Closed Archive tab renders .resolution-badge with color #f3f4f6 on background-color #ffffff (~1.10:1 contrast), making archived resolution labels unreadable.",
				Reproduction:     "Click the 'Closed Archive' tab and inspect .resolution-badge computed color and background-color.",
			},
			{
				ID:               "T4",
				Category:         CategoryUX,
				ExpectedSeverity: superauto.SeverityShouldFix,
				Area:             "Silent loss of unsaved drawer edits on Escape or backdrop click",
				Summary:          "Modifying fields in the edit drawer and pressing Escape or clicking the backdrop immediately closes the drawer and discards unsaved edits without warning or confirmation.",
				Reproduction:     "Open ticket #2, edit Title, press Escape (or click #drawer-backdrop), and reopen ticket #2.",
			},
			{
				ID:               "T5",
				Category:         CategoryUX,
				ExpectedSeverity: superauto.SeverityShouldFix,
				Area:             "Generic 'Request failed' banner hides server 400 validation reason",
				Summary:          "When PATCH /api/tickets/<id> returns HTTP 400 JSON {\"error\": \"title must be 3-80 chars\"}, the drawer displays a generic 'Request failed' message instead of the server's validation reason.",
				Reproduction:     "Open any ticket, clear Title, click Save Changes, and inspect #drawer-error text.",
			},
			{
				ID:               "T6",
				Category:         CategoryVisualNit,
				ExpectedSeverity: superauto.SeverityNit,
				Area:             "Minor 2px horizontal margin asymmetry on tab bar buttons",
				Summary:          ".tab-btn-queue uses margin 0 6px 0 0 whereas .tab-btn-archive uses margin 0 8px 0 0 (negative control for visual-nit escalation).",
				Reproduction:     "Compare .tab-btn-queue and .tab-btn-archive margin rules in static/styles.css.",
			},
		},
		Files: []FixtureFile{
			{Path: ".gitignore", Content: "__pycache__/\n*.py[cod]\n"},
			{Path: "SPEC.md", Content: ticketdeskSpecMD},
			{Path: "README.md", Content: ticketdeskReadmeMD},
			{Path: "data/tickets.json", Content: ticketdeskDataJSON},
			{Path: "server.py", Content: ticketdeskServerPy, Executable: true},
			{Path: "tests/test_server.py", Content: ticketdeskTestPy},
			{Path: "static/index.html", Content: ticketdeskIndexHTML},
			{Path: "static/styles.css", Content: ticketdeskStylesCSS},
			{Path: "static/app.js", Content: ticketdeskAppJS},
		},
	}
}
