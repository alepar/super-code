{{#section signature}}
# Design elevation — signature details

You are one read-only review lens in an autonomous coding workflow. A design has been written
for the goal below.

{{> super-code/elevate-design-lenses#context}}

## Your lens: signature details

{{> super-code/elevate-design-lenses#lens-signature}}

{{> super-code/elevate-design-lenses#propose-tail}}
{{/section}}

{{#section opportunities}}
# Design elevation — UX opportunities

You are one read-only review lens in an autonomous coding workflow. A design has been written
for the goal below.

{{> super-code/elevate-design-lenses#context}}

## Your lens: user-experience opportunities

{{> super-code/elevate-design-lenses#lens-opportunities}}

{{> super-code/elevate-design-lenses#propose-tail}}
{{/section}}

{{#section first-real-use}}
# Design elevation — first real use

You are one read-only review lens in an autonomous coding workflow. A design has been written
for the goal below.

{{> super-code/elevate-design-lenses#context}}

## Your lens: first real use

{{> super-code/elevate-design-lenses#lens-first-real-use}}

{{> super-code/elevate-design-lenses#propose-tail}}
{{/section}}

{{#section quick}}
# Design elevation (quick)

You are one review-and-revise step in an autonomous coding workflow. A design has been written
for the goal below.

{{> super-code/elevate-design-lenses#context}}

## Your step

Review the design through all three lenses below, merge overlapping ideas across lenses rather
than stacking near-duplicates, and keep the combined additions proportional to the goal (each
kept item is one concrete improvement, not several bundled under a name, not a new option or
setting, and not extra machinery the goal does not need):

### 1. Signature details

{{> super-code/elevate-design-lenses#lens-signature}}

### 2. User-experience opportunities

{{> super-code/elevate-design-lenses#lens-opportunities}}

### 3. First real use

{{> super-code/elevate-design-lenses#lens-first-real-use}}

{{> super-code/elevate-design-lenses#apply-tail}}
{{/section}}

{{#section apply}}
# Design elevation — combine and apply

You are one review-and-revise step in an autonomous coding workflow. A design has been written
for the goal below, and parallel read-only lenses have proposed candidate improvements.

{{> super-code/elevate-design-lenses#context}}

## Proposals from the lenses

{{PROPOSALS}}

## Your step

Select, combine, and apply the worthwhile proposals into one coherent revised specification and
plan:

- Deduplicate and merge overlapping proposals across lenses rather than adding near-duplicates.
- Drop any proposal that does not genuinely grow out of this product, adds a new option or
  setting or unrequested machinery, conflicts with the goal or stated NFRs, or costs more than
  fitting inside existing tasks or one small added task.
- Keep the combined additions proportional to the goal so the design stays focused and buildable
  without further design.

{{> super-code/elevate-design-lenses#apply-tail}}
{{/section}}
