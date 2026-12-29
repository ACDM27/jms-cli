//go:build !windows

package main

import (
	"os"
	"syscall"
)

func secure(p string) {
	st, e := os.Lstat(p)
	check(e)
	need(st.Mode()&os.ModeSymlink == 0 && st.Sys().(*syscall.Stat_t).Uid == uint32(os.Getuid()), "配置所有权或类型异常")
	perm := os.FileMode(0600)
	if st.IsDir() {
		perm = 0700
	}
	check(os.Chmod(p, perm))
}

func protect(b []byte, seal bool) []byte {
	panic("此功能仅限 Windows，其他系统请使用独立口令")
}
func nativeApproval(text string) {}
func displayQR(f string)         {}
