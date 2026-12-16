// Package e2e holds cross-package integration tests: the real store, collector,
// LLM manager, pipeline queue, matcher, application engine, tracker and backup
// wired together against httptest servers and a scripted LLM provider. It has
// no production code; see the *_test.go files.
package e2e
