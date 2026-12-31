package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// Legacy .super-code/assets/ paths written by pre-embedded installs (<= v0.24.0).
// install no longer writes them (the binary embeds its own runtime assets),
// while uninstall still cleans up managed legacy assets cleanly.
const (
	installAssetsDir          = ".super-code/assets"
	installAssetsManifestName = ".super-assets-manifest.json"
	installAssetsManifest     = installAssetsDir + "/" + installAssetsManifestName
)

// uninstallVerb is `.super-code/bin/super-code uninstall --from <repo>`.
const uninstallVerb = "uninstall"

// codexRuleRel is where install writes the Codex rule for the binary it
// installs, relative to the repo: Codex loads it as the repo's project rules.
// It names the binary's absolute path, so it is ignored, never committed.
const codexRuleRel = ".codex/rules/super-code.rules"

// codexRule is the Codex project rule for the binary installed in repo, and
// its file.
func codexRule(repo string) (file, rule string, err error) {
	_, rule, ok, err := config().CodexProjectRule(repo)
	if err != nil {
		return "", "", err
	}
	if !ok {
		return "", "", errors.New("the binary's wiring names no installed binary")
	}
	absRepo, err := filepath.Abs(repo)
	if err != nil {
		return "", "", err
	}
	return filepath.Join(absRepo, filepath.FromSlash(codexRuleRel)), rule, nil
}

// ownedCodexRule is whether have is a rules file install wrote: it starts
// with the comment line every engine rule starts with.
func ownedCodexRule(have, rule string) bool {
	header, _, _ := strings.Cut(rule, "\n")
	return strings.HasPrefix(have, header+"\n")
}

// codexRuleWrite is the Codex project rule install would write for the
// binary installed in repo: its file and content, and whether the file
// differs. A rules file install did not write is the project's, and install
// refuses to replace it; it checks that before writing anything.
type codexRuleWrite struct {
	file, rule string
	change     bool
}

func planCodexRule(repo string) (codexRuleWrite, error) {
	if err := confined(repo, codexRuleRel); err != nil {
		return codexRuleWrite{}, err
	}
	file, rule, err := codexRule(repo)
	if err != nil {
		return codexRuleWrite{}, err
	}
	have, err := readOptional(file)
	switch {
	case err != nil:
		return codexRuleWrite{}, err
	case have != "" && have != rule && !ownedCodexRule(have, rule):
		return codexRuleWrite{}, fmt.Errorf("install changed nothing: %s exists and was not written by install; move or remove it and re-run install", codexRuleRel)
	}
	return codexRuleWrite{file, rule, have != rule}, nil
}

// uninstall removes what install put in the repo outside git: the Codex
// project rule and the binary. The committed skills, their manifest,
// .agents/rules/super-code.md, and the git-authority section stay: they
// are the project's history, removed by a commit.
func uninstall(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet(uninstallVerb, flag.ContinueOnError)
	fs.SetOutput(stderr)
	from := fs.String("from", "", "the repository to uninstall from")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *from == "" || fs.NArg() > 0 {
		fmt.Fprintln(stderr, "usage: super-code uninstall --from <repo>")
		return 2
	}
	removed, err := uninstallFrom(*from)
	for _, p := range removed {
		fmt.Fprintln(stdout, "removed "+p)
	}
	if err != nil {
		fmt.Fprintf(stderr, "uninstall: %v\n", err)
		return 6
	}
	fmt.Fprintln(stdout, "uninstall leaves the committed skills, "+installManifest+", "+agentsRuleRel+" and the git-authority section: remove them with a commit if the project no longer wants them.")
	return 0
}

type uninstallAssetsPlan struct {
	present    bool
	assetsPath string
	removes    []string
}

func validAssetManifestRel(rel string) bool {
	if rel == "" || path.IsAbs(rel) || path.Clean(rel) != rel || strings.Contains(rel, "\\") {
		return false
	}
	parts := strings.Split(rel, "/")
	if slices.Contains(parts, "..") {
		return false
	}
	if rel == ".claude-plugin/plugin.json" {
		return true
	}
	return strings.HasPrefix(rel, "skills/") && len(parts) >= 2
}

func readAssetsManifest(repo, relAssetsDir string) (m manifest, ok bool, err error) {
	manifestRel := relAssetsDir + "/" + installAssetsManifestName
	if err := confined(repo, manifestRel); err != nil {
		return m, false, err
	}
	p := filepath.Join(repo, filepath.FromSlash(manifestRel))
	st, err := os.Lstat(p)
	if errors.Is(err, os.ErrNotExist) {
		return manifest{Version: manifestVersion, Files: map[string]manifestEntry{}}, false, nil
	}
	if err != nil {
		return m, false, err
	}
	bad := func(why string) (manifest, bool, error) {
		return m, false, fmt.Errorf("%s is not install's assets manifest: %s; fix or remove it and re-run", manifestRel, why)
	}
	if !st.Mode().IsRegular() {
		return bad("not a regular file")
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return m, false, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return bad(err.Error())
	}
	if _, err := dec.Token(); err != io.EOF {
		return bad("data after the manifest object")
	}
	if m.Version != manifestVersion {
		return bad(fmt.Sprintf("version %d, want %d", m.Version, manifestVersion))
	}
	if m.Files == nil {
		return bad("no files")
	}
	for rel, e := range m.Files {
		if !sha256Re.MatchString(e.SHA256) {
			return bad(fmt.Sprintf("%q has no sha256", rel))
		}
		if !validAssetManifestRel(rel) {
			return bad(fmt.Sprintf("%q is not a managed runtime asset path", rel))
		}
	}
	return m, true, nil
}

func pruneEmptyAssetDirs(assetsDir, rel string) {
	for dir := path.Dir(rel); dir != "." && dir != "/"; dir = path.Dir(dir) {
		if os.Remove(filepath.Join(assetsDir, filepath.FromSlash(dir))) != nil {
			return
		}
	}
}

func planUninstallAssets(repo string) (uninstallAssetsPlan, error) {
	if err := confined(repo, installAssetsDir); err != nil {
		return uninstallAssetsPlan{}, err
	}
	assetsPath := filepath.Join(repo, installAssetsDir)
	st, err := os.Lstat(assetsPath)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return uninstallAssetsPlan{}, nil
	case err != nil:
		return uninstallAssetsPlan{}, err
	case !st.IsDir():
		return uninstallAssetsPlan{}, fmt.Errorf("%s: was not written by install; uninstall changed nothing", installAssetsDir)
	}
	old, haveManifest, err := readAssetsManifest(repo, installAssetsDir)
	if err != nil {
		return uninstallAssetsPlan{}, err
	}
	if !haveManifest {
		return uninstallAssetsPlan{}, fmt.Errorf("%s: was not written by install; uninstall changed nothing", installAssetsDir)
	}
	var removes []string
	for _, rel := range slices.Sorted(maps.Keys(old.Files)) {
		if err := confined(repo, installAssetsDir+"/"+rel); err != nil {
			return uninstallAssetsPlan{}, err
		}
		e := old.Files[rel]
		p := filepath.Join(assetsPath, filepath.FromSlash(rel))
		info, err := os.Lstat(p)
		switch {
		case errors.Is(err, os.ErrNotExist):
		case err != nil:
			return uninstallAssetsPlan{}, err
		case info.Mode().IsRegular():
			have, err := os.ReadFile(p)
			if err != nil {
				return uninstallAssetsPlan{}, err
			}
			if e == (manifestEntry{SHA256: digest(have), Exec: isExec(info.Mode())}) {
				removes = append(removes, rel)
			}
		}
	}
	return uninstallAssetsPlan{
		present:    true,
		assetsPath: assetsPath,
		removes:    removes,
	}, nil
}

// uninstallFrom removes the Codex project rule install wrote, the installed
// binary, and the managed runtime assets from repo, and returns what it
// removed, relative to repo. Any unowned rules file or assets directory is
// refused before changing anything, and user-added or locally modified files
// inside a previously installed assets tree are preserved.
func uninstallFrom(repo string) ([]string, error) {
	if err := confined(repo, codexRuleRel); err != nil {
		return nil, err
	}
	file, rule, err := codexRule(repo)
	if err != nil {
		return nil, err
	}
	have, err := readOptional(file)
	if err != nil {
		return nil, err
	}
	if have != "" && !ownedCodexRule(have, rule) {
		return nil, fmt.Errorf("%s: was not written by install; uninstall changed nothing", codexRuleRel)
	}
	if err := confined(repo, installBinPath); err != nil {
		return nil, err
	}
	assetsPlan, err := planUninstallAssets(repo)
	if err != nil {
		return nil, err
	}

	var removed []string
	if have != "" {
		if err := os.Remove(file); err != nil {
			return nil, err
		}
		removed = append(removed, codexRuleRel)
		for _, d := range []string{".codex/rules", ".codex"} { // left empty by the removal
			if os.Remove(filepath.Join(repo, d)) != nil {
				break
			}
		}
	}
	switch err := os.Remove(filepath.Join(repo, installBinPath)); {
	case err == nil:
		removed = append(removed, installBinPath)
	case !errors.Is(err, os.ErrNotExist):
		return removed, err
	}
	if assetsPlan.present {
		for _, rel := range assetsPlan.removes {
			if err := os.Remove(filepath.Join(assetsPlan.assetsPath, filepath.FromSlash(rel))); err != nil && !errors.Is(err, os.ErrNotExist) {
				return removed, err
			}
			pruneEmptyAssetDirs(assetsPlan.assetsPath, rel)
		}
		if err := os.Remove(filepath.Join(assetsPlan.assetsPath, installAssetsManifestName)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return removed, err
		}
		_ = os.Remove(assetsPlan.assetsPath)
		removed = append(removed, installAssetsDir+"/")
	}
	return removed, nil
}
