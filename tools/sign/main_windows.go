package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"unsafe"
)

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func protect(b []byte, seal bool) []byte {
	in := windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
	var out windows.DataBlob
	if seal {
		check(windows.CryptProtectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out))
	} else {
		check(windows.CryptUnprotectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out))
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte(nil), unsafe.Slice(out.Data, int(out.Size))...)
}
func main() {
	dir := filepath.Join(os.Getenv("LOCALAPPDATA"), "JMS-Release")
	check(os.MkdirAll(dir, 0700))
	path := filepath.Join(dir, "rc1-signing.dpapi")
	if len(os.Args) == 2 && os.Args[1] == "init" {
		pub, k, e := ed25519.GenerateKey(rand.Reader)
		check(e)
		f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		check(e)
		_, e = f.Write(protect(k, true))
		check(e)
		check(f.Close())
		check(os.WriteFile("release.pub", []byte(base64.StdEncoding.EncodeToString(pub)), 0644))
		return
	}
	if len(os.Args) != 2 {
		panic("specify manifest")
	}
	b, e := os.ReadFile(path)
	check(e)
	k := ed25519.PrivateKey(protect(b, false))
	defer clear(k)
	m, e := os.ReadFile(os.Args[1])
	check(e)
	check(os.WriteFile(os.Args[1]+".sig", ed25519.Sign(k, m), 0644))
}
