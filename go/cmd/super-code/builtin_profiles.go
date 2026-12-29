package main

import (
	_ "embed"

	"github.com/alepar/super/wf"
)

//go:embed profiles.toml
var builtinProfilesTOML []byte

// builtinProfiles are the profiles super-code ships. None is a default.
var builtinProfiles = wf.MustParseProfileFile("super-code", builtinProfilesTOML)
