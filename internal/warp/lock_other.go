//go:build !unix && !windows

package warp

func lockFile(string, string) (func(), error) { return func() {}, nil }

func matchOwner(string, string) {}

func syncDir(string) {}
