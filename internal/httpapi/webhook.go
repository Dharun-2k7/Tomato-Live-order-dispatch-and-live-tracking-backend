package httpapi

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// Verify the original bytes before handing the same body to the JSON validator.
func signedWebhook(secret string, tolerance int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		headers := c.Request.Header.Values("X-Signature")
		raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10))
		if err != nil {
			fail(c, 400, "INVALID_BODY", "Cannot read webhook body.")
			return
		}
		if len(headers) != 1 || !validSignature(headers[0], raw, secret, time.Now().Unix(), tolerance) {
			fail(c, 401, "INVALID_SIGNATURE", "A valid, recent webhook signature is required.")
			return
		}
		c.Request.Body = io.NopCloser(bytes.NewReader(raw))
		c.Next()
	}
}

func validSignature(header string, raw []byte, secret string, now, tolerance int64) bool {
	timestamp, signature, ok := strings.Cut(header, ",v1=")
	if !ok || !strings.HasPrefix(timestamp, "t=") || len(signature) != sha256.Size*2 || secret == "" || tolerance <= 0 {
		return false
	}
	timestamp = strings.TrimPrefix(timestamp, "t=")
	seconds, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil || strconv.FormatInt(seconds, 10) != timestamp || seconds < now-tolerance || seconds > now+tolerance {
		return false
	}

	supplied, err := hex.DecodeString(signature)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp + "."))
	mac.Write(raw)
	return hmac.Equal(mac.Sum(nil), supplied)
}
