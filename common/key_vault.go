package common

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"os"
	"strings"
)

// 渠道密钥保险库常量：密文前缀、密钥派生域分隔与 AES-GCM 参数集中管理。
const (
	// KeyVaultCiphertextPrefix 是渠道密钥落盘密文的固定版本前缀。
	KeyVaultCiphertextPrefix = "enc:v1:"

	keyVaultKeyDerivationDomain  = "cgcode-channel-vault:v1:"
	keyVaultNonceSize            = 12
	keyVaultGCMTagSize           = 16
	keyVaultMinFallbackSecretLen = 16

	keyVaultSecretEnvChannel = "CHANNEL_KEY_SECRET"
	keyVaultSecretEnvCrypto  = "CRYPTO_SECRET"
	keyVaultSecretEnvSession = "SESSION_SECRET"
)

// vaultKeyFromEnv 每次实时读取环境变量派生 32 字节 AES-256 密钥，避免缓存导致测试或热更新串味。
// 主密钥顺序：CHANNEL_KEY_SECRET -> CRYPTO_SECRET -> SESSION_SECRET。
// CHANNEL_KEY_SECRET 显式非空时必定启用；回退变量需长度 >= 16 字符才启用。
func vaultKeyFromEnv() ([]byte, bool) {
	masterSecret := os.Getenv(keyVaultSecretEnvChannel)
	explicitPrimary := masterSecret != ""
	if masterSecret == "" {
		for _, envName := range []string{keyVaultSecretEnvCrypto, keyVaultSecretEnvSession} {
			if fallback := os.Getenv(envName); fallback != "" {
				masterSecret = fallback
				break
			}
		}
	}
	if masterSecret == "" {
		return nil, false
	}
	if !explicitPrimary && len(masterSecret) < keyVaultMinFallbackSecretLen {
		return nil, false
	}
	sum := sha256.Sum256([]byte(keyVaultKeyDerivationDomain + masterSecret))
	return sum[:], true
}

func keyVaultAEAD(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("初始化渠道密钥加密算法失败: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("初始化渠道密钥 GCM 模式失败: %w", err)
	}
	return gcm, nil
}

// IsKeyVaultEnabled 返回当前进程环境是否启用了渠道密钥落盘加密。
func IsKeyVaultEnabled() bool {
	_, ok := vaultKeyFromEnv()
	return ok
}

// EncryptChannelSecret 对渠道密钥整体字符串进行 AES-256-GCM 加密。
// 空串、未启用加密或已是密文前缀的字符串原样返回（保证幂等，绝不二次加密）。
func EncryptChannelSecret(plain string) (string, error) {
	if plain == "" || strings.HasPrefix(plain, KeyVaultCiphertextPrefix) {
		return plain, nil
	}
	key, ok := vaultKeyFromEnv()
	if !ok {
		return plain, nil
	}
	gcm, err := keyVaultAEAD(key)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, keyVaultNonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("生成渠道密钥加密随机数失败: %w", err)
	}
	sealed := gcm.Seal(nil, nonce, []byte(plain), nil)
	payload := make([]byte, 0, keyVaultNonceSize+len(sealed))
	payload = append(payload, nonce...)
	payload = append(payload, sealed...)
	return KeyVaultCiphertextPrefix + base64.RawURLEncoding.EncodeToString(payload), nil
}

// DecryptChannelSecret 解密数据库读出的渠道密钥。
// 不带 enc:v1: 前缀的历史明文或空串原样返回；密文若无法解密则返回明确中文错误，绝不把密文当上游 key 使用。
func DecryptChannelSecret(stored string) (string, error) {
	if stored == "" || !strings.HasPrefix(stored, KeyVaultCiphertextPrefix) {
		return stored, nil
	}
	key, ok := vaultKeyFromEnv()
	if !ok {
		return "", fmt.Errorf("渠道密钥处于加密状态，但当前环境未配置有效的解密密钥（请设置 CHANNEL_KEY_SECRET 或长度不少于 %d 位的 CRYPTO_SECRET/SESSION_SECRET）", keyVaultMinFallbackSecretLen)
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(stored, KeyVaultCiphertextPrefix))
	if err != nil {
		return "", fmt.Errorf("渠道密钥密文格式损坏（Base64 解码失败）: %w", err)
	}
	if len(raw) < keyVaultNonceSize+keyVaultGCMTagSize {
		return "", fmt.Errorf("渠道密钥密文长度不足，数据可能已被截断")
	}
	gcm, err := keyVaultAEAD(key)
	if err != nil {
		return "", err
	}
	plain, err := gcm.Open(nil, raw[:keyVaultNonceSize], raw[keyVaultNonceSize:], nil)
	if err != nil {
		return "", fmt.Errorf("渠道密钥解密失败（密钥环境变量与加密时不一致，或密文已被篡改）: %w", err)
	}
	return string(plain), nil
}
