package pcl3api

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/hex"
	"testing"
)

func TestSolveChallenge(t *testing.T) {
	key := "00112233445566778899aabbccddeeff"
	iv := "ffeeddccbbaa99887766554433221100"
	plain := "0123456789abcdef0123456789abcdef"

	kb, _ := hex.DecodeString(key)
	ib, _ := hex.DecodeString(iv)
	pb, _ := hex.DecodeString(plain)
	block, err := aes.NewCipher(kb)
	if err != nil {
		t.Fatal(err)
	}
	ct := make([]byte, len(pb))
	cipher.NewCBCEncrypter(block, ib).CryptBlocks(ct, pb)
	cipherHex := hex.EncodeToString(ct)

	page := `<script>var a=toNumbers("` + key + `"),b=toNumbers("` + iv +
		`"),c=toNumbers("` + cipherHex + `");document.cookie="__test="+toHex(slowAES.decrypt(c,2,a,b));</script>`
	if !isChallenge(page) {
		t.Fatal("应为挑战页")
	}
	got := solveChallenge(page)
	if got != plain {
		t.Fatalf("挑战解算错误：got %s want %s", got, plain)
	}
}

func TestSolveChallengeInvalid(t *testing.T) {
	if got := solveChallenge("var a=toNumbers(\"00\"),b=toNumbers(\"11\"),c=toNumbers(\"22\")"); got != "" {
		t.Fatalf("无效挑战应返回空，得到 %s", got)
	}
	if got := solveChallenge("<html>正常页面</html>"); got != "" {
		t.Fatalf("非挑战页应返回空，得到 %s", got)
	}
}

func TestEndpoint(t *testing.T) {
	got := endpoint("check", map[string]string{"version": "1.2.3"})
	want := BaseURL + "/api/index.php?action=check&version=1.2.3"
	if got != want {
		t.Fatalf("endpoint 错误：got %s want %s", got, want)
	}
}
