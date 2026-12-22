//go:build !windows

package fsx

var transient = func(error) bool { return false }
