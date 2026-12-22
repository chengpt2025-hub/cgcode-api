package common

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func setVaultTestEnv(t *testing.T, channelSecret, cryptoSecret, sessionSecret string) {
	t.Helper()
	t.Setenv(keyVaultSecretEnvChannel, channelSecret)
	t.Setenv(keyVaultSecretEnvCrypto, cryptoSecret)
	t.Setenv(keyVaultSecretEnvSession, sessionSecret)
}

func TestKeyVaultEncryptDecryptRoundTrip(t *testing.T) {
	setVaultTestEnv(t, "test-channel-master-secret-32bytes!", "", "")
	require.True(t, IsKeyVaultEnabled())

	cases := []string{
		"sk-upstream-secret-abcdef123456",
		"sk-key-one\nsk-key-two\nsk-key-three",
		`["sk-json-1","sk-json-2",{"service_account":"vertex"}]`,
		"中文密钥测试\n第二行",
	}
	for _, plain := range cases {
		enc, err := EncryptChannelSecret(plain)
		require.NoError(t, err)
		require.True(t, strings.HasPrefix(enc, KeyVaultCiphertextPrefix))
		require.NotContains(t, enc, "sk-upstream")
		require.NotContains(t, enc, "sk-key-one")

		dec, err := DecryptChannelSecret(enc)
		require.NoError(t, err)
		require.Equal(t, plain, dec)
	}
}

func TestKeyVaultRandomNonceProducesDifferentCiphertexts(t *testing.T) {
	setVaultTestEnv(t, "test-channel-master-secret-32bytes!", "", "")
	plain := "sk-same-plaintext-key-999"
	enc1, err := EncryptChannelSecret(plain)
	require.NoError(t, err)
	enc2, err := EncryptChannelSecret(plain)
	require.NoError(t, err)
	require.NotEqual(t, enc1, enc2, "随机 nonce 应使相同明文每次密文不同")

	dec1, err := DecryptChannelSecret(enc1)
	require.NoError(t, err)
	dec2, err := DecryptChannelSecret(enc2)
	require.NoError(t, err)
	require.Equal(t, plain, dec1)
	require.Equal(t, plain, dec2)
}

func TestKeyVaultWrongKeyFailsDecrypt(t *testing.T) {
	setVaultTestEnv(t, "first-master-secret-key-123456", "", "")
	enc, err := EncryptChannelSecret("sk-secret-under-key-a")
	require.NoError(t, err)

	setVaultTestEnv(t, "second-master-secret-key-654321", "", "")
	dec, err := DecryptChannelSecret(enc)
	require.Error(t, err)
	require.Empty(t, dec)
	require.NotContains(t, err.Error(), "sk-secret-under-key-a")

	// 密钥被完全移除时，密文也不能原样透传给上游
	setVaultTestEnv(t, "", "", "")
	dec, err = DecryptChannelSecret(enc)
	require.Error(t, err)
	require.Empty(t, dec)
}

func TestKeyVaultCorruptedCiphertextReturnsError(t *testing.T) {
	setVaultTestEnv(t, "test-channel-master-secret-32bytes!", "", "")
	enc, err := EncryptChannelSecret("sk-valid-secret-123")
	require.NoError(t, err)

	// 篡改密文最后一个有效字符（避开 RawURLEncoding 末尾 4-bit/2-bit 补位歧义）
	tampered := enc[:len(enc)-4] + "AAAA"
	if tampered == enc {
		tampered = enc[:len(enc)-4] + "BBBB"
	}

	corrupted := []string{
		KeyVaultCiphertextPrefix,
		KeyVaultCiphertextPrefix + "!!!not-base64!!!",
		KeyVaultCiphertextPrefix + "YWJj", // 解码后仅 3 字节
		tampered,
	}
	for _, bad := range corrupted {
		dec, err := DecryptChannelSecret(bad)
		require.Error(t, err, "corrupted ciphertext should fail: %q", bad)
		require.Empty(t, dec)
	}
}

func TestKeyVaultPlaintextEmptyAndIdempotency(t *testing.T) {
	setVaultTestEnv(t, "test-channel-master-secret-32bytes!", "", "")
	dec, err := DecryptChannelSecret("sk-historical-plaintext")
	require.NoError(t, err)
	require.Equal(t, "sk-historical-plaintext", dec)

	for _, empty := range []string{""} {
		enc, err := EncryptChannelSecret(empty)
		require.NoError(t, err)
		require.Equal(t, empty, enc)
		dec, err := DecryptChannelSecret(empty)
		require.NoError(t, err)
		require.Equal(t, empty, dec)
	}

	enc, err := EncryptChannelSecret("sk-encrypt-once")
	require.NoError(t, err)
	again, err := EncryptChannelSecret(enc)
	require.NoError(t, err)
	require.Equal(t, enc, again, "已加密密文再次加密必须原样返回")
	require.Equal(t, 1, strings.Count(again, KeyVaultCiphertextPrefix))
}

func TestKeyVaultDisabledAndFallbackRules(t *testing.T) {
	// 全部清空时禁用，明文原样透传
	setVaultTestEnv(t, "", "", "")
	require.False(t, IsKeyVaultEnabled())
	plain := "sk-default-dev-key"
	enc, err := EncryptChannelSecret(plain)
	require.NoError(t, err)
	require.Equal(t, plain, enc)
	dec, err := DecryptChannelSecret(enc)
	require.NoError(t, err)
	require.Equal(t, plain, dec)

	// CRYPTO_SECRET 过短且 SESSION_SECRET 为空 -> 禁用
	setVaultTestEnv(t, "", "short", "")
	require.False(t, IsKeyVaultEnabled())

	// 回退 SESSION_SECRET 长度 >= 16 -> 启用
	setVaultTestEnv(t, "", "", "0123456789abcdef")
	require.True(t, IsKeyVaultEnabled())

	// 显式 CHANNEL_KEY_SECRET 非空时必定启用
	setVaultTestEnv(t, "explicit-key", "", "0123456789abcdef")
	require.True(t, IsKeyVaultEnabled())
}
