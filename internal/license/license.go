package license

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"time"
)

// signingKey 签发许可证的密钥（二进制内置，勿泄露）
const signingKey = "tmdb-mirror-license-v2-internal-secret-key-2026"

// Validate 校验许可证密钥是否有效。
// 格式: "ULTIMATE-YYYYMMDD-xxxxxxxxxxxx"
// YYYYMMDD 为到期日，xxxxxxxxxxxx 为 HMAC-SHA256 签名前 12 字符
// 返回 (version, expireDate, valid)
func Validate(key string) (string, string, bool) {
	if key == "" {
		return "personal", "", false
	}
	parts := strings.Split(key, "-")
	if len(parts) >= 4 && parts[0] == "ULTIMATE" {
		expireDate := parts[1] + "-" + parts[2] + "-" + parts[3]
		sig := ""
		if len(parts) >= 5 {
			// 剩余部分是签名
			sig = strings.Join(parts[4:], "-")
		}
		if len(expireDate) == 10 && sig != "" {
			if checkSignature("ULTIMATE", expireDate, sig) {
				// 校验到期日
				t, err := time.Parse("2006-01-02", expireDate)
				if err == nil && time.Now().Before(t.Add(24*time.Hour)) {
					return "ultimate", expireDate, true
				}
				return "ultimate", expireDate, false // 已过期
			}
		}
	}
	// 尝试旧格式：ULTIMATE-YYYYMMDD-sig
	if len(parts) >= 3 && parts[0] == "ULTIMATE" {
		dateStr := parts[1]
		if len(dateStr) == 8 {
			expireDate := dateStr[0:4] + "-" + dateStr[4:6] + "-" + dateStr[6:8]
			sig := strings.Join(parts[2:], "-")
			if checkSignature("ULTIMATE", expireDate, sig) {
				t, err := time.Parse("2006-01-02", expireDate)
				if err == nil && time.Now().Before(t.Add(24*time.Hour)) {
					return "ultimate", expireDate, true
				}
				return "ultimate", expireDate, false
			}
		}
	}
	return "invalid", "", false
}

func checkSignature(product, expireDate, providedSig string) bool {
	mac := hmac.New(sha256.New, []byte(signingKey))
	mac.Write([]byte(product + ":" + expireDate))
	expected := hex.EncodeToString(mac.Sum(nil))
	// 取前 12 字符比对（够防碰撞）
	if len(providedSig) > 12 {
		providedSig = providedSig[:12]
	}
	return hmac.Equal([]byte(providedSig), []byte(expected[:12]))
}

// Generate 签发旗舰版许可证密钥。仅供开发/管理用。
func Generate(expireDate string) string {
	mac := hmac.New(sha256.New, []byte(signingKey))
	mac.Write([]byte("ULTIMATE:" + expireDate))
	sig := hex.EncodeToString(mac.Sum(nil))[:12]
	// YYYY-MM-DD → YYYY-MM-DD
	parts := strings.Split(expireDate, "-")
	if len(parts) == 3 {
		return "ULTIMATE-" + parts[0] + "-" + parts[1] + "-" + parts[2] + "-" + sig
	}
	return "ULTIMATE-" + expireDate + "-" + sig
}

// PrintGenerate 打印生成示例（go run main.go -gen-license 用于生成）
func PrintGenerate(expireDate string) string {
	key := Generate(expireDate)
	_, _, valid := Validate(key)
	status := "valid"
	if !valid {
		status = "INVALID"
	}
	return "License Key: " + key + " (" + status + " until " + expireDate + ")\n" +
		"配置: license_key: \"" + key + "\"\n"
}

var _ = strconv.FormatInt
var _ = strings.TrimSpace
