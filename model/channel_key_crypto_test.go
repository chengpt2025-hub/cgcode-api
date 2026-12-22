package model

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func enableChannelKeyVaultTestEnv(t *testing.T, secret string) {
	t.Helper()
	t.Setenv("CHANNEL_KEY_SECRET", secret)
	t.Setenv("CRYPTO_SECRET", "")
	t.Setenv("SESSION_SECRET", "")
}

func setupChannelKeyVaultTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	// 测试 SQLite 文件放在工作目录 .test-runtime 下（持久盘，测试结束自动清理）
	runtimeDir, err := filepath.Abs(".test-runtime")
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(runtimeDir, 0o755))
	t.Setenv("TMPDIR", runtimeDir)

	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "channels.db")), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&Channel{}))

	originalDB := DB
	DB = db
	t.Cleanup(func() {
		DB = originalDB
		sqlDB, sqlErr := db.DB()
		if sqlErr == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func rawChannelKeyColumn(t *testing.T, db *gorm.DB, id int) string {
	t.Helper()
	var stored string
	require.NoError(t, db.Raw("SELECT key FROM channels WHERE id = ?", id).Scan(&stored).Error)
	return stored
}

func TestChannelKeyCreateEncryptsColumnAndFindDecrypts(t *testing.T) {
	enableChannelKeyVaultTestEnv(t, "w1-test-channel-secret-32bytes-abc")
	db := setupChannelKeyVaultTestDB(t)

	cases := []struct {
		name string
		key  string
		want []string
	}{
		{name: "single", key: "sk-live-single-abcdef123456", want: []string{"sk-live-single-abcdef123456"}},
		{name: "multiline", key: "sk-first-111\nsk-second-222\nsk-third-333", want: []string{"sk-first-111", "sk-second-222", "sk-third-333"}},
		{name: "json-array", key: `["sk-json-a","sk-json-b"]`, want: []string{`"sk-json-a"`, `"sk-json-b"`}},
	}
	for i, tc := range cases {
		ch := Channel{Name: fmt.Sprintf("ch-%d", i), Key: tc.key, Models: "gpt-4o", Group: "default"}
		require.NoError(t, db.Create(&ch).Error)
		// AfterSave 后内存结构体仍保持明文
		require.Equal(t, tc.key, ch.Key, "Create 后调用方结构体内存 Key 应保持明文")

		stored := rawChannelKeyColumn(t, db, ch.Id)
		require.True(t, strings.HasPrefix(stored, common.KeyVaultCiphertextPrefix), "底层列必须加密: %s", stored)
		require.NotEqual(t, tc.key, stored)
		require.Equal(t, 1, strings.Count(stored, common.KeyVaultCiphertextPrefix))

		var loaded Channel
		require.NoError(t, db.First(&loaded, ch.Id).Error)
		require.Equal(t, tc.key, loaded.Key)
		require.Equal(t, tc.want, loaded.GetKeys())

		// Omit("key") 查询兼容
		var omitted Channel
		require.NoError(t, db.Omit("key").First(&omitted, ch.Id).Error)
		require.Empty(t, omitted.Key)
	}
}

func TestChannelKeyUpdateSingleColumnEncrypted(t *testing.T) {
	enableChannelKeyVaultTestEnv(t, "w1-test-channel-secret-32bytes-abc")
	db := setupChannelKeyVaultTestDB(t)

	ch := Channel{Name: "update-one", Key: "sk-before-update", Group: "default"}
	require.NoError(t, db.Create(&ch).Error)

	newKey := "sk-after-update-xyz-987654"
	require.NoError(t, db.Model(&Channel{}).Where("id = ?", ch.Id).Update("key", newKey).Error)

	stored := rawChannelKeyColumn(t, db, ch.Id)
	require.True(t, strings.HasPrefix(stored, common.KeyVaultCiphertextPrefix))
	require.NotContains(t, stored, "sk-after-update")

	var loaded Channel
	require.NoError(t, db.First(&loaded, ch.Id).Error)
	require.Equal(t, newKey, loaded.Key)
}

func TestChannelKeyUpdatesMapEncryptedKeepsOtherFields(t *testing.T) {
	enableChannelKeyVaultTestEnv(t, "w1-test-channel-secret-32bytes-abc")
	db := setupChannelKeyVaultTestDB(t)

	ch := Channel{Name: "before-name", Key: "sk-map-old-key", Group: "default"}
	require.NoError(t, db.Create(&ch).Error)

	newKey := "sk-map-new-key-abcdef"
	require.NoError(t, db.Model(&Channel{}).Where("id = ?", ch.Id).
		Updates(map[string]interface{}{"key": newKey, "name": "after-name"}).Error)

	stored := rawChannelKeyColumn(t, db, ch.Id)
	require.True(t, strings.HasPrefix(stored, common.KeyVaultCiphertextPrefix))
	require.NotContains(t, stored, newKey)

	var loaded Channel
	require.NoError(t, db.First(&loaded, ch.Id).Error)
	require.Equal(t, newKey, loaded.Key)
	require.Equal(t, "after-name", loaded.Name, "map 更新中除 key 外的字段不能丢失")

	// 使用字段名 "Key" 作为 map 键也能正确识别加密
	newKeyByFieldName := "sk-field-name-key-777"
	require.NoError(t, db.Model(&Channel{}).Where("id = ?", ch.Id).
		Updates(map[string]interface{}{"Key": newKeyByFieldName}).Error)
	require.True(t, strings.HasPrefix(rawChannelKeyColumn(t, db, ch.Id), common.KeyVaultCiphertextPrefix))
	var loaded2 Channel
	require.NoError(t, db.First(&loaded2, ch.Id).Error)
	require.Equal(t, newKeyByFieldName, loaded2.Key)
}

func TestChannelKeySaveDoesNotDoubleEncrypt(t *testing.T) {
	enableChannelKeyVaultTestEnv(t, "w1-test-channel-secret-32bytes-abc")
	db := setupChannelKeyVaultTestDB(t)

	ch := Channel{Name: "save-test", Key: "sk-save-key-original", Group: "default"}
	require.NoError(t, db.Create(&ch).Error)

	ch.Name = "save-test-2"
	require.NoError(t, db.Save(&ch).Error)
	ch.Name = "save-test-3"
	require.NoError(t, db.Save(&ch).Error)
	require.Equal(t, "sk-save-key-original", ch.Key, "Save 后内存 Key 仍为明文")

	stored := rawChannelKeyColumn(t, db, ch.Id)
	require.True(t, strings.HasPrefix(stored, common.KeyVaultCiphertextPrefix))
	require.Equal(t, 1, strings.Count(stored, common.KeyVaultCiphertextPrefix), "Save 不得二次加密")

	var loaded Channel
	require.NoError(t, db.First(&loaded, ch.Id).Error)
	require.Equal(t, "sk-save-key-original", loaded.Key)
	require.Equal(t, "save-test-3", loaded.Name)
}

func TestChannelKeyMigratePlaintextChannelKeys(t *testing.T) {
	enableChannelKeyVaultTestEnv(t, "w1-test-channel-secret-32bytes-abc")
	db := setupChannelKeyVaultTestDB(t)

	// 使用 SkipHooks 模拟历史明文落库数据（覆盖 200 分批边界，插入 205 行）
	const total = channelKeyMigrationBatchSize + 5
	for i := 0; i < total; i++ {
		row := Channel{Name: fmt.Sprintf("legacy-%d", i), Key: fmt.Sprintf("sk-legacy-plain-%04d", i), Group: "default"}
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&row).Error)
	}
	// 空串与已加密行不应被重复处理
	emptyRow := Channel{Name: "empty-key", Key: "", Group: "default"}
	require.NoError(t, db.Create(&emptyRow).Error)
	encRow := Channel{Name: "already-enc", Key: "sk-already-encrypted", Group: "default"}
	require.NoError(t, db.Create(&encRow).Error)
	alreadyEncBefore := rawChannelKeyColumn(t, db, encRow.Id)

	require.NoError(t, MigratePlaintextChannelKeys())

	for i := 0; i < total; i++ {
		var id int
		require.NoError(t, db.Raw("SELECT id FROM channels WHERE name = ?", fmt.Sprintf("legacy-%d", i)).Scan(&id).Error)
		stored := rawChannelKeyColumn(t, db, id)
		require.True(t, strings.HasPrefix(stored, common.KeyVaultCiphertextPrefix))
		require.NotContains(t, stored, "sk-legacy-plain")
	}
	require.Empty(t, rawChannelKeyColumn(t, db, emptyRow.Id), "空 key 不应被加密")
	alreadyEncAfterFirst := rawChannelKeyColumn(t, db, encRow.Id)
	require.Equal(t, alreadyEncBefore, alreadyEncAfterFirst, "已加密行不应被重新加密")

	// 抽样读回明文一致
	var sample Channel
	require.NoError(t, db.Where("name = ?", "legacy-201").First(&sample).Error)
	require.Equal(t, "sk-legacy-plain-0201", sample.Key)

	// 记录全量密文快照，验证第二次运行完全幂等（密文也不变）
	type rowKV struct {
		Id  int
		Key string
	}
	var beforeSecond []rowKV
	require.NoError(t, db.Raw("SELECT id, key FROM channels ORDER BY id").Scan(&beforeSecond).Error)
	require.NoError(t, MigratePlaintextChannelKeys())
	var afterSecond []rowKV
	require.NoError(t, db.Raw("SELECT id, key FROM channels ORDER BY id").Scan(&afterSecond).Error)
	require.Equal(t, beforeSecond, afterSecond)
}

func TestChannelKeyVaultDisabledKeepsPlaintextBehavior(t *testing.T) {
	enableChannelKeyVaultTestEnv(t, "")
	db := setupChannelKeyVaultTestDB(t)
	require.False(t, common.IsKeyVaultEnabled())

	ch := Channel{Name: "plain-dev", Key: "sk-dev-plain-key", Group: "default"}
	require.NoError(t, db.Create(&ch).Error)
	require.Equal(t, "sk-dev-plain-key", rawChannelKeyColumn(t, db, ch.Id))

	newKey := "sk-dev-updated-plain"
	require.NoError(t, db.Model(&Channel{}).Where("id = ?", ch.Id).Update("key", newKey).Error)
	require.Equal(t, newKey, rawChannelKeyColumn(t, db, ch.Id))

	require.NoError(t, db.Model(&Channel{}).Where("id = ?", ch.Id).Updates(map[string]interface{}{"key": "sk-dev-map-plain"}).Error)
	require.Equal(t, "sk-dev-map-plain", rawChannelKeyColumn(t, db, ch.Id))

	require.NoError(t, MigratePlaintextChannelKeys())
	require.Equal(t, "sk-dev-map-plain", rawChannelKeyColumn(t, db, ch.Id))

	var loaded Channel
	require.NoError(t, db.First(&loaded, ch.Id).Error)
	require.Equal(t, "sk-dev-map-plain", loaded.Key)
}

func TestChannelKeyWrongSecretMakesFindFail(t *testing.T) {
	enableChannelKeyVaultTestEnv(t, "w1-first-secret-key-32-bytes-aaaa")
	db := setupChannelKeyVaultTestDB(t)

	ch := Channel{Name: "wrong-secret", Key: "sk-secret-protected", Group: "default"}
	require.NoError(t, db.Create(&ch).Error)

	t.Setenv("CHANNEL_KEY_SECRET", "w1-other-secret-key-32-bytes-bbbb")
	var loaded Channel
	err := db.First(&loaded, ch.Id).Error
	require.Error(t, err, "密钥环境变量改变后读库必须返回解密错误而非把密文当 key")

	// 移除密钥后读取密文同样必须报错
	t.Setenv("CHANNEL_KEY_SECRET", "")
	err = db.First(&loaded, ch.Id).Error
	require.Error(t, err)
}

func TestChannelKeyUpdateChannelLockedWithEncryptedStorage(t *testing.T) {
	enableChannelKeyVaultTestEnv(t, "w1-test-channel-secret-32bytes-abc")
	db := setupChannelKeyVaultTestDB(t)
	_ = db

	ch := Channel{Name: "locked-plugin", Key: "sk-credential-initial", Status: common.ChannelStatusEnabled, Group: "default"}
	require.NoError(t, db.Create(&ch).Error)

	updated, err := UpdateChannelLocked(ch.Id, func(c *Channel) error {
		require.Equal(t, "sk-credential-initial", c.Key, "UpdateChannelLocked 回调内看到的应是解密后的明文")
		c.Key = "sk-credential-refreshed"
		return nil
	})
	require.NoError(t, err, "加密落库后 SQLite 锁更新不得误判 ErrChannelKeyChanged")
	require.Equal(t, "sk-credential-refreshed", updated.Key)
	require.True(t, strings.HasPrefix(rawChannelKeyColumn(t, DB, ch.Id), common.KeyVaultCiphertextPrefix))

	// 再次仅修改非 key 字段，确认乐观锁校验不误判 key 变更
	_, err = UpdateChannelLocked(ch.Id, func(c *Channel) error {
		c.OtherInfo = `{"touched":true}`
		return nil
	})
	require.NoError(t, err)

	// 绕过锁的外部写入发生在锁内回调期间时，CAS 检测必须返回 ErrChannelKeyChanged 且不覆盖新值
	_, err = UpdateChannelLocked(ch.Id, func(c *Channel) error {
		require.NoError(t, DB.Model(&Channel{}).Where("id = ?", c.Id).Update("key", "sk-external-write").Error)
		c.Key = "sk-should-not-win"
		return nil
	})
	require.ErrorIs(t, err, ErrChannelKeyChanged)

	var loaded Channel
	require.NoError(t, DB.First(&loaded, ch.Id).Error)
	require.Equal(t, "sk-external-write", loaded.Key)
	require.Equal(t, "sk-external-write", rawChannelKeyPlainText(t, DB, ch.Id))
}

func rawChannelKeyPlainText(t *testing.T, db *gorm.DB, id int) string {
	t.Helper()
	plain, err := common.DecryptChannelSecret(rawChannelKeyColumn(t, db, id))
	require.NoError(t, err)
	return plain
}
