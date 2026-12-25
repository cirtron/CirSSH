//go:build !windows

package localfs

func drives() []Entry { return []Entry{{Name: "/", Path: "/", IsDir: true}} }
