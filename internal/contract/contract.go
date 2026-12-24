// Package contract holds the vocabulary shared by several domains: the closed
// value sets and the small helpers that must mean the same thing everywhere.
// It imports no other internal package, so every domain can depend on it
// without cycles; domain packages must not redefine these values themselves.
package contract

// SeniorityLevels is the closed seniority set, best to worst. Profile
// preferences, extraction, filters and the UI all use this one list.
var SeniorityLevels = []string{"intern", "junior", "mid", "senior", "lead", "manager", "director"}
