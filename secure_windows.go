package main

import (
	"golang.org/x/sys/windows"
	"os"
	"unsafe"
)

func secure(p string) {
	info, e := os.Lstat(p)
	check(e)
	need(info.Mode()&os.ModeSymlink == 0, "不允许链接")
	token, e := windows.GetCurrentProcessToken().GetTokenUser()
	check(e)
	sid := token.User.Sid
	old, e := windows.GetNamedSecurityInfo(p, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	check(e)
	owner, _, e := old.Owner()
	check(e)
	need(owner.Equals(sid), "配置不属于当前账号")
	flags := ""
	if info.IsDir() {
		flags = "OICI"
	}
	sd, e := windows.SecurityDescriptorFromString("D:P(A;" + flags + ";FA;;;" + sid.String() + ")")
	check(e)
	acl, _, e := sd.DACL()
	check(e)
	check(windows.SetNamedSecurityInfo(p, windows.SE_FILE_OBJECT, windows.PROTECTED_DACL_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION, nil, nil, acl, nil))
}

func protect(b []byte, seal bool) []byte {
	need(len(b) > 0, "密钥数据为空")
	in := windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
	var out windows.DataBlob
	if seal {
		check(windows.CryptProtectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out))
	} else {
		check(windows.CryptUnprotectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out))
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	buf := unsafe.Slice(out.Data, int(out.Size))
	defer clear(buf)
	return append([]byte(nil), buf...)
}
func nativeApproval(text string) {
	question, e := windows.UTF16PtrFromString(text)
	check(e)
	title, e := windows.UTF16PtrFromString("JMS · 人工批准高权限操作")
	check(e)
	// MB_YESNO | MB_ICONWARNING | MB_DEFBUTTON2 | MB_SETFOREGROUND
	answer, e := windows.MessageBox(0, question, title, 0x10134)
	if answer == 0 {
		check(e)
	}
	need(answer == 6, "用户未批准")
}
func displayQR(f string) {
	name, _ := windows.UTF16PtrFromString(f)
	open, _ := windows.UTF16PtrFromString("open")
	_ = windows.ShellExecute(0, open, name, nil, nil, 1)
}
