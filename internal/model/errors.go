package model

import "errors"

// Sentinel errors shared by the persistence ports and their adapters.
//
// They live in the bottom package (model imports nothing internal) so that a
// port's consumer and its adapter can agree on one error identity without
// importing each other: the llm layer checks model.ErrNotFound /
// model.ErrNoSetting, and the store returns the very same values (aliased as
// store.ErrNotFound / store.ErrNoSetting for its existing callers).

// ErrNotFound is returned when a requested row does not exist.
var ErrNotFound = errors.New("not found")

// ErrNoSetting is returned by a settings read for a missing key.
var ErrNoSetting = errors.New("setting not set")
