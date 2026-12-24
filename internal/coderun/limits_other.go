//go:build !unix && !windows

package coderun

func narrow() {}

func reserve(size int) ([]byte, error) { return make([]byte, size), nil }

func release([]byte) {}
