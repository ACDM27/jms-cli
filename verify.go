package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

//go:embed release.pub
var verificationKey string

func verifyRelease(d string) {
	p := filepath.Join(d, "SHA256SUMS.txt")
	b, e := os.ReadFile(p)
	check(e)
	sig, e := os.ReadFile(p + ".sig")
	check(e)
	pub, e := base64.StdEncoding.DecodeString(strings.TrimSpace(verificationKey))
	check(e)
	need(len(pub) == 32 && ed25519.Verify(pub, b, sig), "清单签名无效")
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	need(len(lines) == 6, "清单不完整")
	seen := map[string]bool{}
	for _, s := range lines {
		h, n, ok := strings.Cut(s, "  ")
		need(ok && ident.MatchString(n) && strings.HasPrefix(n, "jms-3.2.0-rc2-") && strings.HasSuffix(n, ".zip") && !seen[n], "文件名错误")
		seen[n] = true
		data, e := os.ReadFile(filepath.Join(d, n))
		check(e)
		sum := sha256.Sum256(data)
		need(hex.EncodeToString(sum[:]) == h, "摘要不符 "+n)
	}
	fmt.Println("签名有效，六个文件摘要均匹配")
}
