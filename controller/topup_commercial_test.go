package controller

import (
	"crypto/md5"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// 易支付回调测试使用的固定商户号与 MD5 密钥（仅单元测试，不写入任何生产配置）。
const (
	testEpayPartnerID = "1001"
	testEpayKey       = "unit-test-key"
)

// signEpayMD5 按 go-epay 的 MD5 签名规则生成 sign：剔除 sign/sign_type/空值，
// 参数名升序拼接为 k=v&k=v，尾部拼接商户密钥后取小写 MD5 十六进制。
func signEpayMD5(params map[string]string, key string) string {
	filtered := make(map[string]string, len(params))
	for k, v := range params {
		if k == "sign" || k == "sign_type" || v == "" {
			continue
		}
		filtered[k] = v
	}
	keys := make([]string, 0, len(filtered))
	for k := range filtered {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+filtered[k])
	}
	sum := md5.Sum([]byte(strings.Join(parts, "&") + key))
	return hex.EncodeToString(sum[:])
}

// setupEpayCommercialTest 搭建内存 SQLite 与易支付 MD5 测试环境，返回 DB 与测试用户 ID。
// 所有被修改的全局变量在 cleanup 中恢复。
func setupEpayCommercialTest(t *testing.T) (*gorm.DB, int) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.TopUp{}, &model.Log{}))

	oldDB := model.DB
	oldLogDB := model.LOG_DB
	model.DB = db
	model.LOG_DB = db

	oldQuotaPerUnit := common.QuotaPerUnit
	common.QuotaPerUnit = 500000
	oldRedisEnabled := common.RedisEnabled
	common.RedisEnabled = false

	oldPayAddress := operation_setting.PayAddress
	oldEpayID := operation_setting.EpayId
	oldEpayKey := operation_setting.EpayKey
	oldPayMethods := operation_setting.PayMethods
	operation_setting.PayAddress = "http://127.0.0.1:3000"
	operation_setting.EpayId = testEpayPartnerID
	operation_setting.EpayKey = testEpayKey
	operation_setting.PayMethods = []map[string]string{
		{"name": "支付宝", "icon": "SiAlipay", "type": "alipay"},
		{"name": "微信", "icon": "SiWechat", "type": "wxpay"},
	}

	paymentSetting := operation_setting.GetPaymentSetting()
	oldCompliance := paymentSetting.ComplianceConfirmed
	oldTermsVersion := paymentSetting.ComplianceTermsVersion
	paymentSetting.ComplianceConfirmed = true
	paymentSetting.ComplianceTermsVersion = operation_setting.CurrentComplianceTermsVersion

	t.Cleanup(func() {
		model.DB = oldDB
		model.LOG_DB = oldLogDB
		common.QuotaPerUnit = oldQuotaPerUnit
		common.RedisEnabled = oldRedisEnabled
		operation_setting.PayAddress = oldPayAddress
		operation_setting.EpayId = oldEpayID
		operation_setting.EpayKey = oldEpayKey
		operation_setting.PayMethods = oldPayMethods
		paymentSetting.ComplianceConfirmed = oldCompliance
		paymentSetting.ComplianceTermsVersion = oldTermsVersion
		_ = sqlDB.Close()
	})

	user := &model.User{
		Username: "epay-unit-user",
		Password: "password123",
		Status:   common.UserStatusEnabled,
		Quota:    0,
	}
	require.NoError(t, db.Create(user).Error)
	return db, user.Id
}

// seedEpayOrder 写入一条待支付易支付订单。
func seedEpayOrder(t *testing.T, db *gorm.DB, userId int, tradeNo string, money float64, amount int64, method string) {
	t.Helper()
	topUp := &model.TopUp{
		UserId:          userId,
		Amount:          amount,
		Money:           money,
		TradeNo:         tradeNo,
		PaymentMethod:   method,
		PaymentProvider: model.PaymentProviderEpay,
		CreateTime:      common.GetTimestamp(),
		Status:          common.TopUpStatusPending,
	}
	require.NoError(t, db.Create(topUp).Error)
}

// buildEpayCallback 组装回调参数；signTradeStatus 为 false 时不补合法签名（用于伪造签名场景）。
func buildEpayCallback(tradeNo, money, tradeStatus, method string, signValid bool) map[string]string {
	params := map[string]string{
		"pid":          testEpayPartnerID,
		"type":         method,
		"out_trade_no": tradeNo,
		"trade_no":     "EPAY202612230001",
		"name":         "TUC",
		"money":        money,
		"trade_status": tradeStatus,
	}
	if signValid {
		params["sign"] = signEpayMD5(params, testEpayKey)
	} else {
		params["sign"] = "forged-sign"
	}
	params["sign_type"] = "MD5"
	return params
}

// postEpayNotify 以 POST 表单方式调用 EpayNotify 回调路由，返回去除空白的响应体。
func postEpayNotify(t *testing.T, params map[string]string) string {
	t.Helper()
	router := gin.New()
	router.POST("/api/user/epay/notify", EpayNotify)
	router.GET("/api/user/epay/notify", EpayNotify)

	form := url.Values{}
	for k, v := range params {
		form.Set(k, v)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/user/epay/notify", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)
	return strings.TrimSpace(recorder.Body.String())
}

func loadTestUser(t *testing.T, db *gorm.DB, userId int) model.User {
	t.Helper()
	var user model.User
	require.NoError(t, db.First(&user, "id = ?", userId).Error)
	return user
}

func loadTestOrder(t *testing.T, db *gorm.DB, tradeNo string) model.TopUp {
	t.Helper()
	var order model.TopUp
	require.NoError(t, db.First(&order, "trade_no = ?", tradeNo).Error)
	return order
}

// 场景 A：正常金额回调（订单 10.00 元，回调 money=10.00，合法签名）→ 入账成功。
func TestEpayNotifyCreditsMatchingAmount(t *testing.T) {
	db, userId := setupEpayCommercialTest(t)
	const tradeNo = "USR1NO_A001"
	seedEpayOrder(t, db, userId, tradeNo, 10.00, 10, "alipay")

	params := buildEpayCallback(tradeNo, "10.00", "TRADE_SUCCESS", "alipay", true)
	body := postEpayNotify(t, params)

	assert.Equal(t, "success", body)
	user := loadTestUser(t, db, userId)
	assert.Equal(t, 10 * int(common.QuotaPerUnit), user.Quota)
	order := loadTestOrder(t, db, tradeNo)
	assert.Equal(t, common.TopUpStatusSuccess, order.Status)
}

// 场景 B：重复回调幂等——同订单再回调 3 次，额度只加一次。
func TestEpayNotifyIdempotentDuplicateCallbacks(t *testing.T) {
	db, userId := setupEpayCommercialTest(t)
	const tradeNo = "USR1NO_B002"
	seedEpayOrder(t, db, userId, tradeNo, 10.00, 10, "alipay")

	for i := 0; i < 3; i++ {
		params := buildEpayCallback(tradeNo, "10.00", "TRADE_SUCCESS", "alipay", true)
		body := postEpayNotify(t, params)
		assert.Equal(t, "success", body, "duplicate callback %d should be accepted", i)
	}

	user := loadTestUser(t, db, userId)
	assert.Equal(t, 10 * int(common.QuotaPerUnit), user.Quota)
	order := loadTestOrder(t, db, tradeNo)
	assert.Equal(t, common.TopUpStatusSuccess, order.Status)
}

// 场景 C：金额不符攻击——订单 100.00 元，回调合法签名但 money=0.01 → 拒绝入账，订单仍待支付。
func TestEpayNotifyRejectsAmountMismatch(t *testing.T) {
	db, userId := setupEpayCommercialTest(t)
	const tradeNo = "USR1NO_C003"
	seedEpayOrder(t, db, userId, tradeNo, 100.00, 100, "alipay")

	params := buildEpayCallback(tradeNo, "0.01", "TRADE_SUCCESS", "alipay", true)
	body := postEpayNotify(t, params)

	assert.Equal(t, "fail", body)
	user := loadTestUser(t, db, userId)
	assert.Equal(t, 0, user.Quota)
	order := loadTestOrder(t, db, tradeNo)
	assert.Equal(t, common.TopUpStatusPending, order.Status)
}

// 场景 D：伪造签名——篡改金额后签名不匹配 → 拒绝入账，额度不变。
func TestEpayNotifyRejectsForgedSignature(t *testing.T) {
	db, userId := setupEpayCommercialTest(t)
	const tradeNo = "USR1NO_D004"
	seedEpayOrder(t, db, userId, tradeNo, 10.00, 10, "alipay")

	params := buildEpayCallback(tradeNo, "10.00", "TRADE_SUCCESS", "alipay", false)
	body := postEpayNotify(t, params)

	assert.Equal(t, "fail", body)
	user := loadTestUser(t, db, userId)
	assert.Equal(t, 0, user.Quota)
	order := loadTestOrder(t, db, tradeNo)
	assert.Equal(t, common.TopUpStatusPending, order.Status)
}

// 场景 E：交易状态非成功 → 不入账，订单仍待支付。
func TestEpayNotifyIgnoresNonSuccessTradeStatus(t *testing.T) {
	db, userId := setupEpayCommercialTest(t)
	const tradeNo = "USR1NO_E005"
	seedEpayOrder(t, db, userId, tradeNo, 10.00, 10, "alipay")

	params := buildEpayCallback(tradeNo, "10.00", "TRADE_FAIL", "wxpay", true)
	body := postEpayNotify(t, params)

	// 原实现对非成功事件也回 success，仅保证不入账。
	assert.Equal(t, "success", body)
	user := loadTestUser(t, db, userId)
	assert.Equal(t, 0, user.Quota)
	order := loadTestOrder(t, db, tradeNo)
	assert.Equal(t, common.TopUpStatusPending, order.Status)
}

// 场景 F：回调金额格式等价（10.0 vs 10.00）应正常放行。
func TestEpayNotifyAcceptsEquivalentMoneyFormat(t *testing.T) {
	db, userId := setupEpayCommercialTest(t)
	const tradeNo = "USR1NO_F006"
	seedEpayOrder(t, db, userId, tradeNo, 10.00, 10, "wxpay")

	params := buildEpayCallback(tradeNo, "10.0", "TRADE_SUCCESS", "wxpay", true)
	body := postEpayNotify(t, params)

	assert.Equal(t, "success", body)
	user := loadTestUser(t, db, userId)
	assert.Equal(t, 10 * int(common.QuotaPerUnit), user.Quota)
}

// 场景 G：订单不存在 → 拒绝入账，返回 fail。
func TestEpayNotifyRejectsUnknownOrder(t *testing.T) {
	_, _ = setupEpayCommercialTest(t)

	params := buildEpayCallback("USR1NO_G999", "10.00", "TRADE_SUCCESS", "alipay", true)
	body := postEpayNotify(t, params)

	assert.Equal(t, "fail", body)
}

func TestEpayCallbackMoneyToCents(t *testing.T) {
	cents, err := epayCallbackMoneyToCents("10.00")
	require.NoError(t, err)
	assert.Equal(t, int64(1000), cents)

	cents, err = epayCallbackMoneyToCents("10.0")
	require.NoError(t, err)
	assert.Equal(t, int64(1000), cents)

	cents, err = epayCallbackMoneyToCents("0.01")
	require.NoError(t, err)
	assert.Equal(t, int64(1), cents)

	_, err = epayCallbackMoneyToCents("")
	require.Error(t, err)

	_, err = epayCallbackMoneyToCents("-1")
	require.Error(t, err)

	_, err = epayCallbackMoneyToCents("abc")
	require.Error(t, err)
}
