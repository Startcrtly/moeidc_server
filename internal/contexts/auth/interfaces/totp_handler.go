// Package interfaces contains the auth context interfaces layer
package interfaces

import (
	"net/http"

	"moeserver/internal/contexts/auth/application"
	"moeserver/shared/domain"

	"github.com/gin-gonic/gin"
)

// TOTPHandler TOTP处理器
type TOTPHandler struct {
	totpAuthService *application.TOTPAuthService
}

// NewTOTPHandler 创建TOTP处理器
func NewTOTPHandler(totpAuthService *application.TOTPAuthService) *TOTPHandler {
	return &TOTPHandler{
		totpAuthService: totpAuthService,
	}
}

// SetupTOTP 设置TOTP
// @Summary 设置TOTP双因子认证
// @Description 为当前用户生成TOTP密钥和二维码，用于设置双因子认证
// @Tags TOTP
// @Accept json
// @Produce json
// @Success 200 {object} application.SetupTOTPResponse
// @Failure 400 {object} map[string]interface{} "请求参数错误"
// @Failure 401 {object} map[string]interface{} "未认证"
// @Failure 403 {object} map[string]interface{} "权限不足"
// @Failure 500 {object} map[string]interface{} "内部服务器错误"
// @Router /api/v1/auth/totp/setup [post]
// @Security ApiKeyAuth
func (h *TOTPHandler) SetupTOTP(c *gin.Context) {
	// 获取当前登录用户ID
	userID := application.GetCurrentUserID(c)
	if userID == "" {
		application.HandleAuthError(c, domain.NewUnauthorizedError("用户未认证"))
		return
	}

	// 提取客户端信息用于审计日志
	clientInfo := application.ExtractClientInfo(c)
	application.LogUserActivity(c, "totp_setup_attempt", map[string]interface{}{
		"client_ip":  clientInfo.IPAddress,
		"user_agent": clientInfo.UserAgent,
		"device_id":  clientInfo.DeviceID,
	})

	// 构建请求
	request := &application.SetupTOTPRequest{
		UserID: userID,
	}

	// 调用应用服务
	response, err := h.totpAuthService.SetupTOTP(c.Request.Context(), request)
	if err != nil {
		application.HandleAuthError(c, err)
		return
	}

	// 记录成功的TOTP设置
	application.LogUserActivity(c, "totp_setup_success", map[string]interface{}{
		"client_ip":  clientInfo.IPAddress,
		"user_agent": clientInfo.UserAgent,
	})

	c.JSON(http.StatusOK, gin.H{
		"message": "TOTP设置信息生成成功",
		"data":    response,
	})
}

// VerifyTOTPSetup 验证TOTP设置
// @Summary 验证TOTP设置
// @Description 验证用户输入的TOTP验证码，完成TOTP设置
// @Tags TOTP
// @Accept json
// @Produce json
// @Param request body application.VerifyTOTPSetupRequest true "验证TOTP设置请求"
// @Success 200 {object} map[string]interface{} "TOTP设置成功"
// @Failure 400 {object} map[string]interface{} "请求参数错误"
// @Failure 401 {object} map[string]interface{} "未认证"
// @Failure 403 {object} map[string]interface{} "权限不足"
// @Failure 500 {object} map[string]interface{} "内部服务器错误"
// @Router /api/v1/auth/totp/verify-setup [post]
// @Security ApiKeyAuth
func (h *TOTPHandler) VerifyTOTPSetup(c *gin.Context) {
	// 获取当前登录用户ID
	userID := application.GetCurrentUserID(c)
	if userID == "" {
		application.HandleAuthError(c, domain.NewUnauthorizedError("用户未认证"))
		return
	}

	// 提取客户端信息用于审计日志
	clientInfo := application.ExtractClientInfo(c)

	var request application.VerifyTOTPSetupRequest

	// 绑定并验证请求参数
	if err := c.ShouldBindJSON(&request); err != nil {
		application.HandleAuthError(c, domain.NewValidationError("请求参数错误: "+err.Error()))
		return
	}

	// 确保使用当前登录用户的ID
	request.UserID = userID

	// 验证请求
	if err := request.Validate(); err != nil {
		application.HandleAuthError(c, domain.NewValidationError("请求验证失败: "+err.Error()))
		return
	}

	// 记录验证尝试
	application.LogUserActivity(c, "totp_verify_setup_attempt", map[string]interface{}{
		"client_ip":  clientInfo.IPAddress,
		"user_agent": clientInfo.UserAgent,
	})

	// 调用应用服务
	if err := h.totpAuthService.VerifyTOTPSetup(c.Request.Context(), &request); err != nil {
		application.HandleAuthError(c, err)
		return
	}

	// 记录成功的TOTP验证
	application.LogUserActivity(c, "totp_verify_setup_success", map[string]interface{}{
		"client_ip":  clientInfo.IPAddress,
		"user_agent": clientInfo.UserAgent,
	})

	c.JSON(http.StatusOK, gin.H{
		"message": "TOTP设置成功",
	})
}

// DisableTOTP 禁用TOTP
// @Summary 禁用TOTP双因子认证
// @Description 为当前用户禁用TOTP双因子认证
// @Tags TOTP
// @Accept json
// @Produce json
// @Success 200 {object} map[string]interface{} "TOTP禁用成功"
// @Failure 401 {object} map[string]interface{} "未认证"
// @Failure 403 {object} map[string]interface{} "权限不足"
// @Failure 500 {object} map[string]interface{} "内部服务器错误"
// @Router /api/v1/auth/totp/disable [post]
// @Security ApiKeyAuth
func (h *TOTPHandler) DisableTOTP(c *gin.Context) {
	// 获取当前登录用户ID
	userID := application.GetCurrentUserID(c)
	if userID == "" {
		application.HandleAuthError(c, domain.NewUnauthorizedError("用户未认证"))
		return
	}

	// 提取客户端信息用于审计日志
	clientInfo := application.ExtractClientInfo(c)
	application.LogUserActivity(c, "totp_disable_attempt", map[string]interface{}{
		"client_ip":  clientInfo.IPAddress,
		"user_agent": clientInfo.UserAgent,
	})

	// 构建请求
	request := &application.DisableTOTPRequest{
		UserID: userID,
	}

	// 调用应用服务
	if err := h.totpAuthService.DisableTOTP(c.Request.Context(), request); err != nil {
		application.HandleAuthError(c, err)
		return
	}

	// 记录成功的TOTP禁用
	application.LogUserActivity(c, "totp_disable_success", map[string]interface{}{
		"client_ip":  clientInfo.IPAddress,
		"user_agent": clientInfo.UserAgent,
	})

	c.JSON(http.StatusOK, gin.H{
		"message": "TOTP禁用成功",
	})
}

// GetTOTPStatus 获取TOTP状态
// @Summary 获取TOTP状态
// @Description 获取当前用户的TOTP双因子认证状态信息
// @Tags TOTP
// @Accept json
// @Produce json
// @Success 200 {object} application.GetTOTPStatusResponse
// @Failure 401 {object} map[string]interface{} "未认证"
// @Failure 403 {object} map[string]interface{} "权限不足"
// @Failure 500 {object} map[string]interface{} "内部服务器错误"
// @Router /api/v1/auth/totp/status [get]
// @Security ApiKeyAuth
func (h *TOTPHandler) GetTOTPStatus(c *gin.Context) {
	// 获取当前登录用户ID
	userID := application.GetCurrentUserID(c)
	if userID == "" {
		application.HandleAuthError(c, domain.NewUnauthorizedError("用户未认证"))
		return
	}

	// 构建请求
	request := &application.GetTOTPStatusRequest{
		UserID: userID,
	}

	// 调用应用服务
	response, err := h.totpAuthService.GetTOTPStatus(c.Request.Context(), request)
	if err != nil {
		application.HandleAuthError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "获取TOTP状态成功",
		"data":    response,
	})
}

// GetTOTPQRCode 获取TOTP二维码图片
// @Summary 获取TOTP二维码图片
// @Description 返回TOTP设置的二维码图片，用于扫码设置认证器应用
// @Tags TOTP
// @Accept json
// @Produce image/png
// @Success 200 {file} binary "二维码图片"
// @Failure 400 {object} map[string]interface{} "请求参数错误"
// @Failure 401 {object} map[string]interface{} "未认证"
// @Failure 403 {object} map[string]interface{} "权限不足"
// @Failure 500 {object} map[string]interface{} "内部服务器错误"
// @Router /api/v1/auth/totp/qrcode [get]
// @Security ApiKeyAuth
func (h *TOTPHandler) GetTOTPQRCode(c *gin.Context) {
	// 获取当前登录用户ID
	userID := application.GetCurrentUserID(c)
	if userID == "" {
		application.HandleAuthError(c, domain.NewUnauthorizedError("用户未认证"))
		return
	}

	// 提取客户端信息用于审计日志
	clientInfo := application.ExtractClientInfo(c)
	application.LogUserActivity(c, "totp_qrcode_request", map[string]interface{}{
		"client_ip":  clientInfo.IPAddress,
		"user_agent": clientInfo.UserAgent,
	})

	// 构建请求
	request := &application.SetupTOTPRequest{
		UserID: userID,
	}

	// 调用应用服务获取TOTP设置信息
	response, err := h.totpAuthService.SetupTOTP(c.Request.Context(), request)
	if err != nil {
		application.HandleAuthError(c, err)
		return
	}

	// 设置响应头
	c.Header("Content-Type", "image/png")
	c.Header("Cache-Control", "no-cache, no-store, must-revalidate")
	c.Header("Pragma", "no-cache")
	c.Header("Expires", "0")

	// 返回二维码图片
	c.Data(http.StatusOK, "image/png", response.QRCode)
}

// ValidateTOTPCode 验证TOTP代码（用于登录时的双因子认证）
// @Summary 验证TOTP代码
// @Description 在登录过程中验证用户输入的TOTP验证码
// @Tags TOTP
// @Accept json
// @Produce json
// @Param request body application.TwoFactorLoginRequest true "双因子认证登录请求"
// @Success 200 {object} application.TwoFactorLoginResponse
// @Failure 400 {object} map[string]interface{} "请求参数错误"
// @Failure 401 {object} map[string]interface{} "验证码错误"
// @Failure 500 {object} map[string]interface{} "内部服务器错误"
// @Router /api/v1/auth/totp/validate [post]
func (h *TOTPHandler) ValidateTOTPCode(c *gin.Context) {
	// 提取客户端信息用于审计日志
	clientInfo := application.ExtractClientInfo(c)

	var request application.TwoFactorLoginRequest

	// 绑定并验证请求参数
	if err := c.ShouldBindJSON(&request); err != nil {
		application.HandleAuthError(c, domain.NewValidationError("请求参数错误: "+err.Error()))
		return
	}

	// 验证请求
	if err := request.Validate(); err != nil {
		application.HandleAuthError(c, domain.NewValidationError("请求验证失败: "+err.Error()))
		return
	}

	// 记录验证尝试
	application.LogUserActivity(c, "totp_validate_attempt", map[string]interface{}{
		"client_ip":  clientInfo.IPAddress,
		"user_agent": clientInfo.UserAgent,
		"code_type":  request.CodeType,
		"session_id": request.SessionID,
	})

	// 根据验证码类型调用不同的验证方法
	if request.CodeType == "totp" {
		h.validateTOTPLogin(c, &request)
	} else if request.CodeType == "recovery" {
		h.validateRecoveryCodeLogin(c, &request)
	} else {
		application.HandleAuthError(c, domain.NewValidationError("不支持的验证码类型"))
	}
}

// validateTOTPLogin 验证TOTP登录
func (h *TOTPHandler) validateTOTPLogin(c *gin.Context, request *application.TwoFactorLoginRequest) {
	// 提取客户端信息用于审计日志
	clientInfo := application.ExtractClientInfo(c)

	// 这里需要先获取双因子认证会话中的用户ID
	// 由于这是登录过程中的验证，用户还没有完全登录，所以不能使用GetCurrentUserID
	// 需要通过双因子认证会话ID来获取用户信息

	// 完成双因子认证会话
	session, err := h.totpAuthService.CompleteTwoFactorSession(c.Request.Context(), request.SessionID)
	if err != nil {
		application.LogUserActivity(c, "totp_login_session_invalid", map[string]interface{}{
			"client_ip":  clientInfo.IPAddress,
			"user_agent": clientInfo.UserAgent,
			"session_id": request.SessionID,
		})
		application.HandleAuthError(c, domain.NewUnauthorizedError("双因子认证会话无效"))
		return
	}

	// 验证TOTP代码
	validateRequest := &application.ValidateTOTPCodeRequest{
		UserID: session.UserID(),
		Code:   request.Code,
	}

	validateResponse, err := h.totpAuthService.ValidateTOTPCode(c.Request.Context(), validateRequest)
	if err != nil || !validateResponse.Valid {
		application.LogUserActivity(c, "totp_login_code_invalid", map[string]interface{}{
			"client_ip":  clientInfo.IPAddress,
			"user_agent": clientInfo.UserAgent,
			"user_id":    session.UserID(),
		})
		application.HandleAuthError(c, domain.NewUnauthorizedError("TOTP验证码错误"))
		return
	}

	// 记录成功的TOTP登录
	application.LogUserActivity(c, "totp_login_success", map[string]interface{}{
		"client_ip":  clientInfo.IPAddress,
		"user_agent": clientInfo.UserAgent,
		"user_id":    session.UserID(),
	})

	// 构建响应
	response := &application.TwoFactorLoginResponse{
		SessionID: session.SessionID(),
		// 这里需要从会话中获取用户信息，暂时简化处理
		User: &application.UserDTO{
			ID: session.UserID(),
		},
		ExpiresAt: session.ExpiresAt(),
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "双因子认证成功",
		"data":    response,
	})
}

// validateRecoveryCodeLogin 验证恢复代码登录
func (h *TOTPHandler) validateRecoveryCodeLogin(c *gin.Context, request *application.TwoFactorLoginRequest) {
	// 提取客户端信息用于审计日志
	clientInfo := application.ExtractClientInfo(c)

	// 完成双因子认证会话
	session, err := h.totpAuthService.CompleteTwoFactorSession(c.Request.Context(), request.SessionID)
	if err != nil {
		application.LogUserActivity(c, "recovery_code_login_session_invalid", map[string]interface{}{
			"client_ip":  clientInfo.IPAddress,
			"user_agent": clientInfo.UserAgent,
			"session_id": request.SessionID,
		})
		application.HandleAuthError(c, domain.NewUnauthorizedError("双因子认证会话无效"))
		return
	}

	// 验证恢复代码
	validateRequest := &application.ValidateRecoveryCodeRequest{
		UserID: session.UserID(),
		Code:   request.Code,
	}

	validateResponse, err := h.totpAuthService.ValidateRecoveryCode(c.Request.Context(), validateRequest)
	if err != nil || !validateResponse.Valid {
		application.LogUserActivity(c, "recovery_code_login_invalid", map[string]interface{}{
			"client_ip":  clientInfo.IPAddress,
			"user_agent": clientInfo.UserAgent,
			"user_id":    session.UserID(),
		})
		application.HandleAuthError(c, domain.NewUnauthorizedError("恢复代码错误或已使用"))
		return
	}

	// 记录成功的恢复代码登录
	application.LogUserActivity(c, "recovery_code_login_success", map[string]interface{}{
		"client_ip":  clientInfo.IPAddress,
		"user_agent": clientInfo.UserAgent,
		"user_id":    session.UserID(),
	})

	// 构建响应
	response := &application.TwoFactorLoginResponse{
		SessionID: session.SessionID(),
		// 这里需要从会话中获取用户信息，暂时简化处理
		User: &application.UserDTO{
			ID: session.UserID(),
		},
		ExpiresAt: session.ExpiresAt(),
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "恢复代码验证成功",
		"data":    response,
	})
}

// GenerateRecoveryCodes 生成恢复代码
// @Summary 生成恢复代码
// @Description 为当前用户生成新的恢复代码，用于在无法使用TOTP时进行双因子认证
// @Tags TOTP
// @Accept json
// @Produce json
// @Success 200 {object} application.GenerateRecoveryCodesResponse
// @Failure 401 {object} map[string]interface{} "未认证"
// @Failure 403 {object} map[string]interface{} "权限不足"
// @Failure 500 {object} map[string]interface{} "内部服务器错误"
// @Router /api/v1/auth/totp/recovery-codes/generate [post]
// @Security ApiKeyAuth
func (h *TOTPHandler) GenerateRecoveryCodes(c *gin.Context) {
	// 获取当前登录用户ID
	userID := application.GetCurrentUserID(c)
	if userID == "" {
		application.HandleAuthError(c, domain.NewUnauthorizedError("用户未认证"))
		return
	}

	// 提取客户端信息用于审计日志
	clientInfo := application.ExtractClientInfo(c)
	application.LogUserActivity(c, "recovery_codes_generate_attempt", map[string]interface{}{
		"client_ip":  clientInfo.IPAddress,
		"user_agent": clientInfo.UserAgent,
	})

	// 构建请求
	request := &application.GenerateRecoveryCodesRequest{
		UserID: userID,
	}

	// 调用应用服务
	response, err := h.totpAuthService.GenerateRecoveryCodes(c.Request.Context(), request)
	if err != nil {
		application.HandleAuthError(c, err)
		return
	}

	// 记录成功的恢复代码生成
	application.LogUserActivity(c, "recovery_codes_generate_success", map[string]interface{}{
		"client_ip":   clientInfo.IPAddress,
		"user_agent":  clientInfo.UserAgent,
		"codes_count": len(response.Codes),
	})

	c.JSON(http.StatusOK, gin.H{
		"message": "恢复代码生成成功",
		"data":    response,
		"warning": "请妥善保存这些恢复代码，它们只会显示一次",
	})
}

// GetRecoveryCodesStatus 获取恢复代码状态
// @Summary 获取恢复代码状态
// @Description 获取当前用户的恢复代码使用统计信息
// @Tags TOTP
// @Accept json
// @Produce json
// @Success 200 {object} map[string]interface{}
// @Failure 401 {object} map[string]interface{} "未认证"
// @Failure 403 {object} map[string]interface{} "权限不足"
// @Failure 500 {object} map[string]interface{} "内部服务器错误"
// @Router /api/v1/auth/totp/recovery-codes/status [get]
// @Security ApiKeyAuth
func (h *TOTPHandler) GetRecoveryCodesStatus(c *gin.Context) {
	// 获取当前登录用户ID
	userID := application.GetCurrentUserID(c)
	if userID == "" {
		application.HandleAuthError(c, domain.NewUnauthorizedError("用户未认证"))
		return
	}

	// 获取TOTP状态（包含恢复代码数量）
	request := &application.GetTOTPStatusRequest{
		UserID: userID,
	}

	response, err := h.totpAuthService.GetTOTPStatus(c.Request.Context(), request)
	if err != nil {
		application.HandleAuthError(c, err)
		return
	}

	// 构建恢复代码状态响应
	statusData := gin.H{
		"user_id":            response.UserID,
		"totp_enabled":       response.Enabled,
		"backup_codes_count": response.BackupCodesCount,
		"has_backup_codes":   response.BackupCodesCount > 0,
		"last_used_at":       response.LastUsedAt,
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "获取恢复代码状态成功",
		"data":    statusData,
	})
}

// GetUserTOTPPolicy 获取用户TOTP策略信息
// @Summary 获取用户TOTP策略信息
// @Description 获取当前用户的TOTP策略配置和合规性信息
// @Tags TOTP
// @Accept json
// @Produce json
// @Success 200 {object} application.UserTOTPPolicyInfo
// @Failure 401 {object} map[string]interface{} "未认证"
// @Failure 500 {object} map[string]interface{} "内部服务器错误"
// @Router /api/v1/auth/totp/policy [get]
// @Security ApiKeyAuth
func (h *TOTPHandler) GetUserTOTPPolicy(c *gin.Context) {
	// 获取当前登录用户ID
	userID := application.GetCurrentUserID(c)
	if userID == "" {
		application.HandleAuthError(c, domain.NewUnauthorizedError("用户未认证"))
		return
	}

	// 调用应用服务
	policyInfo, err := h.totpAuthService.GetUserTOTPPolicyInfo(c.Request.Context(), userID)
	if err != nil {
		application.HandleAuthError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "获取TOTP策略信息成功",
		"data":    policyInfo,
	})
}
