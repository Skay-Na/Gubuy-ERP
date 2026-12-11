package controllers

import (
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"
)

// GetVersion 返回后端构建信息。
// APP_GIT_COMMIT / APP_BUILD_TIME 由部署脚本在 Docker 构建时注入
//（Dockerfile: ARG GIT_COMMIT -> ENV APP_GIT_COMMIT），
// 用于核对「生产到底跑的是哪个提交」；本地 go run 未注入时显示 unknown。
// 公开接口（无需 JWT），不含任何敏感信息。
// @Summary GetVersion
// @Description 返回后端构建信息（公开接口，无需鉴权）
// @Tags System
// @Success 200 {object} APIResponse
// @ID get_api_version
// @Router /api/version [get]
func GetVersion(c *gin.Context) {
	commit := os.Getenv("APP_GIT_COMMIT")
	if commit == "" {
		commit = "unknown"
	}
	buildTime := os.Getenv("APP_BUILD_TIME")
	if buildTime == "" {
		buildTime = "unknown"
	}
	c.JSON(http.StatusOK, gin.H{
		"code": 0,
		"data": gin.H{
			"commit":      commit,
			"build_time":  buildTime,
			"server_time": time.Now().Format("2006-01-02 15:04:05"),
		},
	})
}
