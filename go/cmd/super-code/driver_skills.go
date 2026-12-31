package main

import "github.com/alepar/super-code/go/superauto"

// driverSkills is the registry of driver skills: the skills/<Skill>/SKILL.md
// that starts the workflow entry <Entry>.
//
// Owns: the one list of {Skill, Entry} pairs; entries come from the
// superauto.Entry* constants, never string literals.
// Does not: hold paths, descriptions or file contents; supercode.AssetsFS
// embeds the driver SKILL.md files.
// Extend by: a new driver skill is one row here (plus its SKILL.md); the
// driver lint ranges over this list and keeps no copy.
var driverSkills = []struct{ Skill, Entry string }{
	{"super-code", superauto.EntrySuperCode},
	{"super-roast", superauto.EntrySuperRoast},
}
