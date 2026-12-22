package model

import (
	"strconv"
	"sync"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// setupCommercialRedeemFixture 搭建一张未使用卡密与一个零额度测试用户。
func setupCommercialRedeemFixture(t *testing.T, quota int) (userId int, key string) {
	t.Helper()
	require.NoError(t, DB.AutoMigrate(&Redemption{}))
	require.NoError(t, DB.Session(&gorm.Session{AllowGlobalUpdate: true}).Unscoped().Delete(&Redemption{}).Error)
	t.Cleanup(func() {
		require.NoError(t, DB.Session(&gorm.Session{AllowGlobalUpdate: true}).Unscoped().Delete(&Redemption{}).Error)
		DB.Exec("DELETE FROM users")
		DB.Exec("DELETE FROM logs")
	})

	user := &User{
		Username: "commercial-redeem-user",
		Password: "password123",
		Status:   common.UserStatusEnabled,
		Quota:    0,
	}
	require.NoError(t, DB.Create(user).Error)

	key = "20000000000000000000000000000001"
	redemption := &Redemption{
		Name:        "commercial-redeem",
		Key:         key,
		Status:      common.RedemptionCodeStatusEnabled,
		Quota:       quota,
		CreatedTime: common.GetTimestamp(),
	}
	require.NoError(t, DB.Create(redemption).Error)
	return user.Id, key
}

// TestCommercialRedeemConcurrentExactlyOnce：20 个 goroutine 并发兑换同一张卡密，
// 全局恰好成功 1 次，额度只入账一次，卡密状态变为已使用。
//
// 说明：SQLite 单写者串行执行事务；生产 PostgreSQL 下行锁 + 状态 CAS
// （WHERE status = enabled）同样保证只有一个事务能把 enabled 翻成 used。
func TestCommercialRedeemConcurrentExactlyOnce(t *testing.T) {
	userId, key := setupCommercialRedeemFixture(t, 300)

	const goroutines = 20
	successes := make(chan struct{}, goroutines)
	var wg sync.WaitGroup
	wg.Add(goroutines)
	for i := 0; i < goroutines; i++ {
		go func() {
			defer wg.Done()
			if _, err := Redeem(key, userId); err == nil {
				successes <- struct{}{}
			}
		}()
	}
	wg.Wait()
	close(successes)

	successCount := len(successes)
	assert.Equal(t, 1, successCount, "exactly one concurrent redeem should succeed")

	var user User
	require.NoError(t, DB.First(&user, "id = ?", userId).Error)
	assert.Equal(t, 300, user.Quota, "quota must be credited exactly once")

	var redemption Redemption
	require.NoError(t, DB.First(&redemption, "key = ?", key).Error)
	assert.Equal(t, common.RedemptionCodeStatusUsed, redemption.Status)
	assert.Equal(t, userId, redemption.UsedUserId)
}

// TestCommercialRedeemConcurrentCrossUserExactlyOnce：不同用户并发兑换同一张卡密，
// 仍只能有一个用户成功入账。
func TestCommercialRedeemConcurrentCrossUserExactlyOnce(t *testing.T) {
	_, key := setupCommercialRedeemFixture(t, 300)

	users := make([]*User, 3)
	for i := range users {
		users[i] = &User{
			Username: "commercial-redeem-user-x" + strconv.Itoa(i),
			Password: "password123",
			Status:   common.UserStatusEnabled,
			Quota:    0,
			AffCode:  "aff-commercial-" + strconv.Itoa(i),
		}
		require.NoError(t, DB.Create(users[i]).Error)
	}

	const goroutines = 18
	successCount := int64(0)
	var mu sync.Mutex
	var wg sync.WaitGroup
	wg.Add(goroutines)
	for i := 0; i < goroutines; i++ {
		go func(idx int) {
			defer wg.Done()
			if _, err := Redeem(key, users[idx%len(users)].Id); err == nil {
				mu.Lock()
				successCount++
				mu.Unlock()
			}
		}(i)
	}
	wg.Wait()

	assert.Equal(t, int64(1), successCount, "cross-user concurrent redeem must succeed exactly once")

	credited := 0
	for _, u := range users {
		var fresh User
		require.NoError(t, DB.First(&fresh, "id = ?", u.Id).Error)
		if fresh.Quota == 300 {
			credited++
		}
		assert.LessOrEqual(t, fresh.Quota, 300)
	}
	assert.Equal(t, 1, credited, "exactly one user should be credited")
}

// TestCommercialRedeemRejectsExpiredCode：过期卡密不可兑换。
func TestCommercialRedeemRejectsExpiredCode(t *testing.T) {
	userId, key := setupCommercialRedeemFixture(t, 300)
	require.NoError(t, DB.Model(&Redemption{}).Where("key = ?", key).
		Update("expired_time", common.GetTimestamp()-60).Error)

	_, err := Redeem(key, userId)
	require.ErrorIs(t, err, ErrRedeemFailed)

	var user User
	require.NoError(t, DB.First(&user, "id = ?", userId).Error)
	assert.Equal(t, 0, user.Quota)

	var redemption Redemption
	require.NoError(t, DB.First(&redemption, "key = ?", key).Error)
	assert.Equal(t, common.RedemptionCodeStatusEnabled, redemption.Status)
}

// TestCommercialRedeemRejectsDisabledCode：已禁用卡密不可兑换。
func TestCommercialRedeemRejectsDisabledCode(t *testing.T) {
	userId, key := setupCommercialRedeemFixture(t, 300)
	require.NoError(t, DB.Model(&Redemption{}).Where("key = ?", key).
		Update("status", common.RedemptionCodeStatusDisabled).Error)

	_, err := Redeem(key, userId)
	require.ErrorIs(t, err, ErrRedeemFailed)

	var user User
	require.NoError(t, DB.First(&user, "id = ?", userId).Error)
	assert.Equal(t, 0, user.Quota)
}
