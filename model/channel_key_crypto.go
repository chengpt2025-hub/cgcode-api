package model

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

const channelKeyMigrationBatchSize = 200

// encryptChannelKeyMap 处理 Updates(map) / Update("key", ...) 写入路径：
// 直接替换 map 中 key 列对应的值，保留 map 中其余字段（如 name）不变，绝不引入重复键。
func encryptChannelKeyMap(stmt *gorm.Statement, m map[string]interface{}) error {
	for k, v := range m {
		if stmt.Schema != nil {
			field := stmt.Schema.LookUpField(k)
			if field != nil && field.DBName != "key" {
				continue
			}
			if field == nil && k != "key" && !strings.EqualFold(k, "key") {
				continue
			}
		} else if k != "key" {
			continue
		}
		s, ok := v.(string)
		if !ok || s == "" {
			continue
		}
		encrypted, err := common.EncryptChannelSecret(s)
		if err != nil {
			return err
		}
		m[k] = encrypted
	}
	return nil
}

// encryptChannelKeyForStatement 在写库 SQL 生成前加密密钥列；已带 enc:v1: 前缀时幂等跳过。
func encryptChannelKeyForStatement(tx *gorm.DB) error {
	if tx == nil || tx.Statement == nil {
		return nil
	}
	stmt := tx.Statement
	if stmt.Dest != nil {
		switch dest := stmt.Dest.(type) {
		case map[string]interface{}:
			return encryptChannelKeyMap(stmt, dest)
		case *map[string]interface{}:
			if dest != nil {
				return encryptChannelKeyInMapPtr(stmt, *dest)
			}
			return nil
		case []map[string]interface{}:
			for _, m := range dest {
				if err := encryptChannelKeyMap(stmt, m); err != nil {
					return err
				}
			}
			return nil
		case *[]map[string]interface{}:
			if dest != nil {
				for _, m := range *dest {
					if err := encryptChannelKeyMap(stmt, m); err != nil {
						return err
					}
				}
			}
			return nil
		}
	}

	if stmt.Schema == nil {
		return nil
	}
	field := stmt.Schema.LookUpField("Key")
	if field == nil {
		return nil
	}

	// 对结构体或切片 Dest，读取 Dest 中真实字段值（兼容 Model(&Channel{}).Updates(Channel{...}) 时 receiver 为空结构体的场景）
	if stmt.Dest != nil {
		rv := reflect.ValueOf(stmt.Dest)
		for rv.Kind() == reflect.Ptr {
			if rv.IsNil() {
				return nil
			}
			rv = rv.Elem()
		}
		switch rv.Kind() {
		case reflect.Struct:
			val, _ := field.ValueOf(stmt.Context, rv)
			raw, _ := val.(string)
			encrypted, err := common.EncryptChannelSecret(raw)
			if err != nil {
				return err
			}
			if encrypted != raw {
				tx.Statement.SetColumn(field.Name, encrypted)
			}
			return nil
		case reflect.Slice, reflect.Array:
			for i := 0; i < rv.Len(); i++ {
				elem := rv.Index(i)
				for elem.Kind() == reflect.Ptr {
					if elem.IsNil() {
						break
					}
					elem = elem.Elem()
				}
				if elem.Kind() != reflect.Struct {
					continue
				}
				val, _ := field.ValueOf(stmt.Context, elem)
				raw, _ := val.(string)
				encrypted, err := common.EncryptChannelSecret(raw)
				if err != nil {
					return err
				}
				if encrypted != raw {
					if err := field.Set(stmt.Context, elem, encrypted); err != nil {
						return err
					}
				}
			}
			return nil
		}
	}
	return nil
}

func encryptChannelKeyInMapPtr(stmt *gorm.Statement, m map[string]interface{}) error {
	return encryptChannelKeyMap(stmt, m)
}

// restoreInMemoryPlaintext 将写入时临时替换为密文的内存结构体恢复为明文，
// 避免调用方在 Create/Save 之后立刻使用 ch.Key 或 ch.GetKeys() 时拿到密文。
func restoreInMemoryPlaintext(tx *gorm.DB, channel *Channel) error {
	if channel != nil && channel.Key != "" && strings.HasPrefix(channel.Key, common.KeyVaultCiphertextPrefix) {
		plain, err := common.DecryptChannelSecret(channel.Key)
		if err != nil {
			return err
		}
		channel.Key = plain
	}
	if tx != nil && tx.Statement != nil && tx.Statement.Dest != nil {
		if dest, ok := tx.Statement.Dest.(*Channel); ok && dest != nil && dest != channel {
			if dest.Key != "" && strings.HasPrefix(dest.Key, common.KeyVaultCiphertextPrefix) {
				plain, err := common.DecryptChannelSecret(dest.Key)
				if err != nil {
					return err
				}
				dest.Key = plain
			}
		}
	}
	return nil
}

func (channel *Channel) BeforeSave(tx *gorm.DB) error {
	return encryptChannelKeyForStatement(tx)
}

func (channel *Channel) BeforeCreate(tx *gorm.DB) error {
	return encryptChannelKeyForStatement(tx)
}

func (channel *Channel) BeforeUpdate(tx *gorm.DB) error {
	return encryptChannelKeyForStatement(tx)
}

func (channel *Channel) AfterSave(tx *gorm.DB) error {
	return restoreInMemoryPlaintext(tx, channel)
}

func (channel *Channel) AfterCreate(tx *gorm.DB) error {
	return restoreInMemoryPlaintext(tx, channel)
}

func (channel *Channel) AfterUpdate(tx *gorm.DB) error {
	return restoreInMemoryPlaintext(tx, channel)
}

// AfterFind 将数据库密文自动解密回内存明文。Omit("key") 时 channel.Key 为空串，安全跳过。
func (channel *Channel) AfterFind(_ *gorm.DB) error {
	if channel.Key == "" {
		return nil
	}
	plain, err := common.DecryptChannelSecret(channel.Key)
	if err != nil {
		return err
	}
	channel.Key = plain
	channel.Keys = nil
	return nil
}

// MigratePlaintextChannelKeys 将 channels 表中尚未加密的存量明文 key 分批迁移为密文。
// 未启用加密时立即返回 nil（零开销）；所有更新走 UpdateColumn 且密文带前缀，天然幂等。
func MigratePlaintextChannelKeys() error {
	if DB == nil || !common.IsKeyVaultEnabled() {
		return nil
	}
	stmt := &gorm.Statement{DB: DB}
	if err := stmt.Parse(&Channel{}); err != nil {
		return fmt.Errorf("解析渠道表结构失败: %w", err)
	}
	if !DB.Migrator().HasTable(stmt.Table) {
		return nil
	}
	tableName := stmt.Table
	likePattern := common.KeyVaultCiphertextPrefix + "%"

	type plaintextRow struct {
		Id  int
		Key string
	}

	var migrated int64
	for {
		var batch []plaintextRow
		err := DB.Table(tableName).
			Select("id", "key").
			Where("key IS NOT NULL AND key != '' AND key NOT LIKE ?", likePattern).
			Order("id").
			Limit(channelKeyMigrationBatchSize).
			Scan(&batch).Error
		if err != nil {
			return fmt.Errorf("查询待迁移明文渠道密钥失败: %w", err)
		}
		if len(batch) == 0 {
			break
		}
		for _, row := range batch {
			encrypted, err := common.EncryptChannelSecret(row.Key)
			if err != nil {
				return fmt.Errorf("加密存量渠道密钥失败 (channel_id=%d): %w", row.Id, err)
			}
			if !strings.HasPrefix(encrypted, common.KeyVaultCiphertextPrefix) {
				return fmt.Errorf("存量渠道密钥加密未生效 (channel_id=%d)", row.Id)
			}
			if err := DB.Table(tableName).Where("id = ?", row.Id).UpdateColumn("key", encrypted).Error; err != nil {
				return fmt.Errorf("更新存量加密渠道密钥失败 (channel_id=%d): %w", row.Id, err)
			}
			migrated++
		}
	}
	if migrated > 0 {
		common.SysLog(fmt.Sprintf("channel key vault: migrated %d plaintext channel keys to encrypted storage", migrated))
	}
	return nil
}
