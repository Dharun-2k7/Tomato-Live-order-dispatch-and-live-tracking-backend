package httpapi

import (
	"crypto/hmac"
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"
)

const mockKey = "isolated-test-provider"

func signMock(body string, ts int64) string {
	mac := hmac.New(sha256.New, []byte(mockKey))
	fmt.Fprintf(mac, "%d.%s", ts, body)
	return fmt.Sprintf("t=%d,v1=%x", ts, mac.Sum(nil))
}

func TestSignature(t *testing.T) {
	const now = 1800000000
	const body = `{ "id" : "evt_test" }`
	valid := signMock(body, now)
	for _, offset := range []int64{-301, -300, 0, 300, 301} {
		got := validSignature(signMock(body, now+offset), []byte(body), mockKey, now, 300)
		if got != (offset >= -300 && offset <= 300) {
			t.Errorf("offset %d", offset)
		}
	}
	for _, bad := range []string{"", "t=1", "v1=x", valid + ",v1=0", valid + ",t=2", valid[:len(valid)-1], strings.Replace(valid, "v1=", "v1=GG", 1), strings.Replace(valid, "1800000000", "9223372036854775807", 1)} {
		if validSignature(bad, []byte(body), mockKey, now, 300) {
			t.Error("accepted malformed header")
		}
	}
	if validSignature(valid, []byte(body+" "), mockKey, now, 300) ||
		validSignature(valid, []byte(body), "wrong", now, 300) ||
		validSignature(valid, []byte(body), mockKey, now+61, 60) {
		t.Fatal("failed signature or timestamp validation")
	}
}
