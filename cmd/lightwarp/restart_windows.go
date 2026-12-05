package main

// restartSelf is not available on Windows: there is no exec.
func restartSelf() func() error { return nil }
