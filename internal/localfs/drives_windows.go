//go:build windows

package localfs

import "golang.org/x/sys/windows"

func drives() []Entry {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil
	}
	var out []Entry
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) != 0 {
			d := string(rune('A'+i)) + ":\\"
			out = append(out, Entry{Name: d, Path: d, IsDir: true})
		}
	}
	return out
}
