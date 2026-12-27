//go:build e2e

package main

import "github.com/zalando/go-keyring"

// The UI tests (npm run e2e:build) run where no OS keychain is, so keys live in
// memory there. The tag is never set for a build people use.
func init() { keyring.MockInit() }
