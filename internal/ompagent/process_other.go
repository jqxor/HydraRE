//go:build !windows

package ompagent

type processTree struct{}

func newProcessTree(int) *processTree { return nil }

func (*processTree) close() {}
