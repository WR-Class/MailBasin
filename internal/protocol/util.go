package protocol

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"regexp"
	"strings"
	"time"
)

func randomToken(bytesLen int) (string, error) {
	buf := make([]byte, bytesLen)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return strings.TrimRight(base64.URLEncoding.EncodeToString(buf), "="), nil
}

func randomUUID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	buf[6] = (buf[6] & 0x0f) | 0x40
	buf[8] = (buf[8] & 0x3f) | 0x80
	hexed := make([]byte, 32)
	hex.Encode(hexed, buf)
	return string(hexed[0:8]) + "-" + string(hexed[8:12]) + "-" + string(hexed[12:16]) + "-" + string(hexed[16:20]) + "-" + string(hexed[20:32]), nil
}

func maskSecret(value string, keep int) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if keep <= 0 || len(value) <= keep {
		return "********"
	}
	return "********" + value[len(value)-keep:]
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.RFC3339)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func normalizeAccountIDSelection(primary string, values []string) []string {
	rawValues := make([]string, 0, 1+len(values))
	rawValues = append(rawValues, primary)
	rawValues = append(rawValues, values...)
	seen := map[string]struct{}{}
	out := make([]string, 0, len(rawValues))
	for _, raw := range rawValues {
		for _, token := range splitAccountIDTokens(raw) {
			if _, ok := seen[token]; ok {
				continue
			}
			seen[token] = struct{}{}
			out = append(out, token)
		}
	}
	return out
}

func splitAccountIDTokens(value string) []string {
	return strings.FieldsFunc(value, func(r rune) bool {
		switch r {
		case ',', '，', ';', '；', '|', '\n', '\r', '\t', ' ':
			return true
		default:
			return false
		}
	})
}

var (
	contextOTPRegex = regexp.MustCompile(`(?i)(?:openai|chatgpt|otp|code|verification|验证码|验证|代码)[^\d]{0,80}(\d{6})`)
	plainOTPRegex   = regexp.MustCompile(`\b(\d{6})\b`)
)

func ExtractOTP(text string) string {
	// 上下文命中还要检查边界：「验证码」后面的 6 位数字，可能只是邮件正文里把
	// 收件人的邮箱地址带出来了——例如「邮箱验证码 matrix202440，您好：」里的
	// 202440。它跟 matrix202440 是同一个词，却被旧的正则当成了验证码，而真正的
	// 验证码在下一句「您的验证码是：696762」里。要求命中的数字前后都不是 ASCII
	// 字母或数字，才能排除「更长标识符的一段」；不满足就继续找下一个上下文命中，
	// 全都不满足时还有 plainOTPRegex 兜底。
	for _, match := range contextOTPRegex.FindAllStringSubmatchIndex(text, -1) {
		if len(match) < 4 || match[2] < 0 || match[3] < 0 {
			continue
		}
		start, end := match[2], match[3]
		if start > 0 && isASCIIAlnum(text[start-1]) {
			continue
		}
		if end < len(text) && isASCIIAlnum(text[end]) {
			continue
		}
		if code := text[start:end]; validOTP(code) {
			return code
		}
	}
	for _, matches := range plainOTPRegex.FindAllStringSubmatch(text, -1) {
		if len(matches) == 2 && validOTP(matches[1]) {
			return matches[1]
		}
	}
	return ""
}

// isASCIIAlnum 判断一个字节是不是 ASCII 字母或数字。
func isASCIIAlnum(char byte) bool {
	return (char >= '0' && char <= '9') || (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z')
}

func extractOTP(text string) string {
	return ExtractOTP(text)
}

func validOTP(code string) bool {
	return len(code) == 6 && code != "000000"
}

func firstNonZeroTime(values ...time.Time) time.Time {
	for _, value := range values {
		if !value.IsZero() {
			return value
		}
	}
	return time.Time{}
}

func normalizeICloudIMAPEmail(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}
