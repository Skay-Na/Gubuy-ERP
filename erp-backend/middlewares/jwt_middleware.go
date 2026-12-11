package middlewares

import (
	"erp-backend/config"
	"erp-backend/models"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"
)

const adminTokenDuration = 7 * 24 * time.Hour

var JwtKey []byte

var errJWTSecretMissing = errors.New("JWT_SECRET must be configured with at least 32 bytes")

// ConfigureJWTSecret installs the signing key from explicit configuration.
// It intentionally has no built-in fallback so production cannot silently
// issue tokens with a publicly known secret.
func ConfigureJWTSecret(secret string) error {
	if len([]byte(secret)) < 32 {
		JwtKey = nil
		return errJWTSecretMissing
	}
	JwtKey = []byte(secret)
	return nil
}

func LoadJWTSecretFromEnvironment() error {
	return ConfigureJWTSecret(os.Getenv("JWT_SECRET"))
}

type Claims struct {
	Username string `json:"username"`
	Epoch    int    `json:"epoch"` // 签发时的全局令牌版本，与当前版本不一致即失效（L-1 吊销机制）
	jwt.RegisteredClaims
}

// ---------- Token Epoch：全局令牌版本（JWT 主动吊销） ----------
// 管理员改密码 / 员工 PIN 变更时递增版本号，使所有已签发 Token 立即失效。
// 中间件每请求比对 claims.Epoch 与当前版本（30 秒内存缓存，避免每请求查库）。

const SettingTokenEpoch = "token_epoch"

var (
	epochMu     sync.Mutex
	epochCached int
	epochLoaded time.Time
)

// TokenEpoch 返回当前全局令牌版本（带 30 秒缓存）
func TokenEpoch() int {
	epochMu.Lock()
	defer epochMu.Unlock()
	if time.Since(epochLoaded) < 30*time.Second {
		return epochCached
	}
	// 测试/无数据库环境：返回默认版本 1，保证签发与校验口径一致
	if config.DB == nil {
		if epochCached <= 0 {
			epochCached = 1
		}
		epochLoaded = time.Now()
		return epochCached
	}
	var setting models.SystemSetting
	err := config.DB.Where("setting_key = ?", SettingTokenEpoch).First(&setting).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		// 首次运行：初始化为 1，使部署前签发的旧 Token（epoch=0）全部失效一次
		epochCached, epochLoaded = 1, time.Now()
		setting = models.SystemSetting{SettingKey: SettingTokenEpoch, Value: "1"}
		config.DB.Create(&setting)
		return epochCached
	}
	if err != nil {
		// 查库异常时保守沿用上次值（默认 1），避免数据库抖动锁死全站
		if epochCached <= 0 {
			epochCached = 1
		}
		epochLoaded = time.Now()
		return epochCached
	}
	v, convErr := strconv.Atoi(setting.Value)
	if convErr != nil || v <= 0 {
		v = 1
	}
	epochCached, epochLoaded = v, time.Now()
	return v
}

// BumpTokenEpoch 递增全局令牌版本，使所有已签发 Token 立即失效
func BumpTokenEpoch() {
	current := TokenEpoch()
	next := current + 1
	epochMu.Lock()
	defer epochMu.Unlock()
	if err := config.DB.Model(&models.SystemSetting{}).
		Where("setting_key = ?", SettingTokenEpoch).
		Update("value", strconv.Itoa(next)).Error; err == nil {
		epochCached, epochLoaded = next, time.Now()
	}
}

// GenerateToken 签发管理员 JWT，登录后七天内无需再次输入密码。
func GenerateToken(username string) (string, error) {
	return GenerateTokenWithDuration(username, adminTokenDuration)
}

// GenerateTokenWithDuration 按指定有效期签发 JWT
func GenerateTokenWithDuration(username string, duration time.Duration) (string, error) {
	if len(JwtKey) < 32 {
		return "", errJWTSecretMissing
	}
	expirationTime := time.Now().Add(duration)
	claims := &Claims{
		Username: username,
		Epoch:    TokenEpoch(),
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expirationTime),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(JwtKey)
}

func authenticate(c *gin.Context) bool {
	authHeader := c.GetHeader("Authorization")
	if authHeader == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"code": 401, "msg": "未登录，无权访问"})
		c.Abort()
		return false
	}

	parts := strings.SplitN(authHeader, " ", 2)
	if !(len(parts) == 2 && parts[0] == "Bearer") {
		c.JSON(http.StatusUnauthorized, gin.H{"code": 401, "msg": "Token 格式错误"})
		c.Abort()
		return false
	}

	claims := &Claims{}
	token, err := jwt.ParseWithClaims(parts[1], claims, func(token *jwt.Token) (interface{}, error) {
		if len(JwtKey) < 32 {
			return nil, errJWTSecretMissing
		}
		return JwtKey, nil
	})
	if err != nil || !token.Valid {
		c.JSON(http.StatusUnauthorized, gin.H{"code": 401, "msg": "无效的 Token 或 Token 已过期"})
		c.Abort()
		return false
	}

	// 令牌版本校验：密码/PIN 变更等凭证操作会使旧 Token 立即失效（吊销机制）
	if claims.Epoch != TokenEpoch() {
		c.JSON(http.StatusUnauthorized, gin.H{"code": 401, "msg": "登录状态已失效（凭证已更新），请重新登录"})
		c.Abort()
		return false
	}

	c.Set("username", claims.Username)
	return true
}

// AuthRequired JWT 认证中间件
func AuthRequired() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !authenticate(c) {
			return
		}
		username := c.GetString("username")
		if !strings.HasPrefix(username, "emp_") {
			return
		}
		var employee models.Employee
		if err := config.DB.Where("emp_no = ?", strings.TrimPrefix(username, "emp_")).First(&employee).Error; err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"code": 401, "msg": "员工身份无效，请重新登录"})
			c.Abort()
			return
		}
		if !employee.CanUseEmployeeAccess(time.Now()) {
			c.JSON(http.StatusUnauthorized, gin.H{"code": 401, "msg": "员工已离职，终端权限已停用"})
			c.Abort()
		}
	}
}

// AdminAuthRequired 管理员权限校验中间件。员工身份采用 emp_ 前缀，管理员账号不使用该前缀。
func AdminAuthRequired() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !authenticate(c) {
			return
		}
		if strings.HasPrefix(c.GetString("username"), "emp_") {
			c.JSON(http.StatusForbidden, gin.H{"code": 403, "msg": "需要管理员权限"})
			c.Abort()
		}
	}
}
