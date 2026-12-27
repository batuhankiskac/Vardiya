//go:build !server

package main

// serverMode is true in the build that serves the UI to a browser (tag
// "server"): the frontend tests drive the real app that way.
const serverMode = false
