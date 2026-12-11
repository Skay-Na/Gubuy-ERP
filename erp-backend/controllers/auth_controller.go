package controllers

import (
	"erp-backend/config"
	"erp-backend/middlewares"
	"erp-backend/models"
	"erp-backend/utils"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

type UpdateAdminPasswordRequest struct {
	OldPassword string `json:"old_password" binding:"required"`
	NewPassword string `json:"new_password" binding:"required"`
}

type VerifyAdminPasswordRequest struct {
	// Username 可选：多管理员场景按用户名登录（运维 3.4）；留空时兼容旧门户登录=第一条管理员记录
	Username string `json:"username"`
	Password string `json:"password" binding:"required"`
}

type CreateAdminAccountRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required,min=6"`
}

type InitAdminRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

// UpdateAdminPassword 修改管理员密码
// @Summary 更新管理员密码
// @Description 更新管理员密码
// @Tags Admin
// @Accept json
// @Produce json
// @Param body body UpdateAdminPasswordRequest true "管理员密码修改参数"
// @Success 200 {object} APIResponse "成功响应"
// @Security ApiKeyAuth
// @ID put_api_admin_password
// @Router /api/admin/password [put]
func UpdateAdminPassword(c *gin.Context) {
	var req UpdateAdminPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		FailBadRequest(c, "参数错误")
		return
	}

	// 按当前登录用户定位管理员，避免多管理员场景下误改第一条记录
	currentUser := c.GetString("username")
	if currentUser == "" {
		FailUnauthorized(c, "未识别当前登录用户")
		return
	}
	var admin models.AdminUser
	if err := config.DB.Where("username = ?", currentUser).First(&admin).Error; err != nil {
		FailNotFound(c, "未找到当前登录的管理员账户")
		return
	}

	// 密码使用 bcrypt 对比（存量明文已在登录路径一次性升级，此处不再保留明文回退）
	if err := bcrypt.CompareHashAndPassword([]byte(admin.Password), []byte(req.OldPassword)); err != nil {
		FailUnauthorized(c, "旧密码错误")
		return
	}

	// 加密新密码
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		FailInternal(c, "密码加密失败")
		return
	}

	if err := config.DB.Model(&admin).Update("password", string(hashedPassword)).Error; err != nil {
		FailInternal(c, "密码更新失败")
		return
	}

	// 令牌版本递增：使所有已签发 Token（含当前会话）立即失效，须重新登录
	middlewares.BumpTokenEpoch()

	OKWithMsg(c, "密码修改成功，请重新登录", nil)
}

// VerifyAdminPassword 门户入口管理员验证
// @Summary VerifyAdminPassword
// @Description VerifyAdminPassword
// @Tags Admin
// @Accept json
// @Produce json
// @Param body body VerifyAdminPasswordRequest true "管理员登录参数"
// @Success 200 {object} APIResponse "成功响应"
// @ID post_api_admin_verify
// @Router /api/admin/verify [post]
func VerifyAdminPassword(c *gin.Context) {
	var req VerifyAdminPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		FailBadRequest(c, "参数错误")
		return
	}

	// 防爆破：该接口无鉴权且暴露在公网，按 IP 限流（15 分钟内失败 10 次即锁定）
	limitKey := "adminpwd:" + c.ClientIP()
	if !utils.LoginAllowed(limitKey) {
		remain := utils.LoginLockedRemainSeconds(limitKey)
		FailLimitExceeded(c, fmt.Sprintf("尝试次数过多，请 %d 分钟后再试", (remain+59)/60))
		return
	}

	// 多管理员：传了用户名按用户名定位；未传保持旧行为（单管理员=第一条记录，向后兼容）
	var admin models.AdminUser
	query := config.DB
	if req.Username != "" {
		query = query.Where("username = ?", req.Username)
	}
	if err := query.First(&admin).Error; err != nil {
		FailNotFound(c, "未找到管理员账户")
		return
	}

	// 密码使用 bcrypt 对比（已确认 erp_db.admin_users 全部为 bcrypt 哈希，删除明文兼容回退）
	if err := bcrypt.CompareHashAndPassword([]byte(admin.Password), []byte(req.Password)); err != nil {
		utils.RecordLoginFailure(limitKey)
		FailUnauthorized(c, "密码错误")
		return
	}
	utils.ResetLoginFailures(limitKey)

	// 生成 JWT Token
	token, err := middlewares.GenerateToken(admin.Username)
	if err != nil {
		FailInternal(c, "生成 Token 失败")
		return
	}

	OKWithMsg(c, "验证成功", gin.H{
		"token":    token,
		"username": admin.Username,
	})
}

// CheckAdminStatus 检查系统是否已初始化管理员
// @Summary CheckAdminStatus
// @Description CheckAdminStatus
// @Tags Admin
// @Accept json
// @Produce json
// @Success 200 {object} APIResponse "成功响应"
// @ID get_api_admin_status
// @Router /api/admin/status [get]
func CheckAdminStatus(c *gin.Context) {
	var count int64
	if err := config.DB.Model(&models.AdminUser{}).Count(&count).Error; err != nil {
		FailInternal(c, "数据库查询失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"code":        200,
		"initialized": count > 0,
	})
}

// InitAdmin 初始化第一个管理员
// @Summary InitAdmin
// @Description InitAdmin
// @Tags Admin
// @Accept json
// @Produce json
// @Param body body InitAdminRequest true "初始化管理员参数"
// @Success 200 {object} APIResponse "成功响应"
// @ID post_api_admin_init
// @Router /api/admin/init [post]
func InitAdmin(c *gin.Context) {
	var count int64
	config.DB.Model(&models.AdminUser{}).Count(&count)
	if count > 0 {
		FailBadRequest(c, "系统已初始化，不可重复操作")
		return
	}

	var req InitAdminRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		FailBadRequest(c, "参数错误")
		return
	}

	// 对初始密码进行加密
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		FailInternal(c, "密码加密失败")
		return
	}

	admin := models.AdminUser{
		Username: req.Username,
		Password: string(hashedPassword),
	}
	if err := config.DB.Create(&admin).Error; err != nil {
		FailInternal(c, "初始化管理员失败")
		return
	}

	OKWithMsg(c, "系统初始化成功", nil)
}

// ListAdminAccounts 多管理员：列出管理员账号（运维 3.4，不回传密码）
// @Summary ListAdminAccounts
// @Description 列出全部管理员账号
// @Tags Admin
// @Produce json
// @Success 200 {object} APIResponse "成功响应"
// @Security ApiKeyAuth
// @ID get_api_admin_accounts
// @Router /api/admin/accounts [get]
func ListAdminAccounts(c *gin.Context) {
	var admins []models.AdminUser
	if err := config.DB.Select("id, username, created_at, updated_at").Order("id").Find(&admins).Error; err != nil {
		FailInternal(c, "查询管理员账号失败")
		return
	}
	OK(c, admins)
}

// CreateAdminAccount 新增管理员账号（运维 3.4：多人共管时可在操作历史中区分操作人）
// @Summary CreateAdminAccount
// @Description 新增管理员账号（密码 bcrypt 存储）
// @Tags Admin
// @Accept json
// @Produce json
// @Param body body CreateAdminAccountRequest true "新管理员账号参数"
// @Success 200 {object} APIResponse "成功响应"
// @Security ApiKeyAuth
// @ID post_api_admin_accounts
// @Router /api/admin/accounts [post]
func CreateAdminAccount(c *gin.Context) {
	var req CreateAdminAccountRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		FailBadRequest(c, "参数错误：用户名必填，密码至少 6 位")
		return
	}

	var count int64
	config.DB.Model(&models.AdminUser{}).Where("username = ?", req.Username).Count(&count)
	if count > 0 {
		FailBadRequest(c, "用户名已存在")
		return
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		FailInternal(c, "密码加密失败")
		return
	}

	if err := config.DB.Create(&models.AdminUser{Username: req.Username, Password: string(hashedPassword)}).Error; err != nil {
		FailInternal(c, "创建管理员账号失败")
		return
	}

	OKWithMsg(c, "管理员账号已创建", nil)
}
