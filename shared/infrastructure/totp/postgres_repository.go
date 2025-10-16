package totp

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"
)

// PostgresTOTPRepository PostgreSQL TOTP仓储实现
type PostgresTOTPRepository struct {
	db *gorm.DB
}

// NewPostgresTOTPRepository 创建PostgreSQL TOTP仓储
func NewPostgresTOTPRepository(db *gorm.DB) TOTPRepository {
	return &PostgresTOTPRepository{
		db: db,
	}
}

// SaveTOTPSecret 保存TOTP密钥
func (r *PostgresTOTPRepository) SaveTOTPSecret(ctx context.Context, userTOTP *UserTOTP) error {
	if userTOTP == nil {
		return fmt.Errorf("userTOTP cannot be nil")
	}

	// 设置时间戳
	now := time.Now()
	if userTOTP.CreatedAt.IsZero() {
		userTOTP.CreatedAt = now
	}
	userTOTP.UpdatedAt = now

	// 使用GORM的Save方法，会自动处理插入或更新
	result := r.db.WithContext(ctx).Save(userTOTP)
	if result.Error != nil {
		return fmt.Errorf("failed to save TOTP secret: %w", result.Error)
	}

	return nil
}

// GetTOTPSecret 获取TOTP密钥
func (r *PostgresTOTPRepository) GetTOTPSecret(ctx context.Context, userID string) (*UserTOTP, error) {
	if userID == "" {
		return nil, fmt.Errorf("userID cannot be empty")
	}

	var userTOTP UserTOTP
	result := r.db.WithContext(ctx).Where("user_id = ?", userID).First(&userTOTP)
	if result.Error != nil {
		if result.Error == gorm.ErrRecordNotFound {
			return nil, nil // 返回nil表示未找到，不是错误
		}
		return nil, fmt.Errorf("failed to get TOTP secret: %w", result.Error)
	}

	return &userTOTP, nil
}

// UpdateTOTPStatus 更新TOTP状态
func (r *PostgresTOTPRepository) UpdateTOTPStatus(ctx context.Context, userID string, enabled bool) error {
	if userID == "" {
		return fmt.Errorf("userID cannot be empty")
	}

	result := r.db.WithContext(ctx).Model(&UserTOTP{}).
		Where("user_id = ?", userID).
		Updates(map[string]interface{}{
			"enabled":    enabled,
			"updated_at": time.Now(),
		})

	if result.Error != nil {
		return fmt.Errorf("failed to update TOTP status: %w", result.Error)
	}

	if result.RowsAffected == 0 {
		return fmt.Errorf("no TOTP record found for user %s", userID)
	}

	return nil
}

// UpdateLastUsedAt 更新最后使用时间
func (r *PostgresTOTPRepository) UpdateLastUsedAt(ctx context.Context, userID string) error {
	if userID == "" {
		return fmt.Errorf("userID cannot be empty")
	}

	now := time.Now()
	result := r.db.WithContext(ctx).Model(&UserTOTP{}).
		Where("user_id = ?", userID).
		Updates(map[string]interface{}{
			"last_used_at": &now,
			"updated_at":   now,
		})

	if result.Error != nil {
		return fmt.Errorf("failed to update last used time: %w", result.Error)
	}

	return nil
}

// DeleteTOTPSecret 删除TOTP密钥
func (r *PostgresTOTPRepository) DeleteTOTPSecret(ctx context.Context, userID string) error {
	if userID == "" {
		return fmt.Errorf("userID cannot be empty")
	}

	// 使用事务删除TOTP配置和相关的恢复代码
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 删除恢复代码
		if err := tx.Where("user_id = ?", userID).Delete(&RecoveryCode{}).Error; err != nil {
			return fmt.Errorf("failed to delete recovery codes: %w", err)
		}

		// 删除TOTP配置
		result := tx.Where("user_id = ?", userID).Delete(&UserTOTP{})
		if result.Error != nil {
			return fmt.Errorf("failed to delete TOTP secret: %w", result.Error)
		}

		return nil
	})
}

// SaveRecoveryCodes 保存恢复代码
func (r *PostgresTOTPRepository) SaveRecoveryCodes(ctx context.Context, userID string, codes []RecoveryCode) error {
	if userID == "" {
		return fmt.Errorf("userID cannot be empty")
	}
	if len(codes) == 0 {
		return fmt.Errorf("codes cannot be empty")
	}

	// 使用事务删除旧的恢复代码并插入新的
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 删除现有的恢复代码
		if err := tx.Where("user_id = ?", userID).Delete(&RecoveryCode{}).Error; err != nil {
			return fmt.Errorf("failed to delete existing recovery codes: %w", err)
		}

		// 批量插入新的恢复代码
		if err := tx.Create(&codes).Error; err != nil {
			return fmt.Errorf("failed to save recovery codes: %w", err)
		}

		// 更新用户TOTP配置中的恢复代码数量
		if err := tx.Model(&UserTOTP{}).
			Where("user_id = ?", userID).
			Update("backup_codes_count", len(codes)).Error; err != nil {
			return fmt.Errorf("failed to update backup codes count: %w", err)
		}

		return nil
	})
}

// GetRecoveryCodes 获取恢复代码
func (r *PostgresTOTPRepository) GetRecoveryCodes(ctx context.Context, userID string) ([]RecoveryCode, error) {
	if userID == "" {
		return nil, fmt.Errorf("userID cannot be empty")
	}

	var codes []RecoveryCode
	result := r.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Order("created_at ASC").
		Find(&codes)

	if result.Error != nil {
		return nil, fmt.Errorf("failed to get recovery codes: %w", result.Error)
	}

	return codes, nil
}

// GetRecoveryCodeByHash 根据哈希获取恢复代码
func (r *PostgresTOTPRepository) GetRecoveryCodeByHash(ctx context.Context, userID, codeHash string) (*RecoveryCode, error) {
	if userID == "" || codeHash == "" {
		return nil, fmt.Errorf("userID and codeHash cannot be empty")
	}

	var code RecoveryCode
	result := r.db.WithContext(ctx).
		Where("user_id = ? AND code_hash = ?", userID, codeHash).
		First(&code)

	if result.Error != nil {
		if result.Error == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get recovery code: %w", result.Error)
	}

	return &code, nil
}

// MarkRecoveryCodeUsed 标记恢复代码为已使用
func (r *PostgresTOTPRepository) MarkRecoveryCodeUsed(ctx context.Context, userID, codeHash string) error {
	if userID == "" || codeHash == "" {
		return fmt.Errorf("userID and codeHash cannot be empty")
	}

	now := time.Now()
	result := r.db.WithContext(ctx).Model(&RecoveryCode{}).
		Where("user_id = ? AND code_hash = ? AND used = false", userID, codeHash).
		Updates(map[string]interface{}{
			"used":    true,
			"used_at": &now,
		})

	if result.Error != nil {
		return fmt.Errorf("failed to mark recovery code as used: %w", result.Error)
	}

	if result.RowsAffected == 0 {
		return fmt.Errorf("recovery code not found or already used")
	}

	// 更新用户TOTP配置中的恢复代码数量
	var count int64
	if err := r.db.WithContext(ctx).Model(&RecoveryCode{}).
		Where("user_id = ? AND used = false", userID).
		Count(&count).Error; err != nil {
		return fmt.Errorf("failed to count unused recovery codes: %w", err)
	}

	if err := r.db.WithContext(ctx).Model(&UserTOTP{}).
		Where("user_id = ?", userID).
		Update("backup_codes_count", count).Error; err != nil {
		return fmt.Errorf("failed to update backup codes count: %w", err)
	}

	return nil
}

// CountUnusedRecoveryCodes 统计未使用的恢复代码数量
func (r *PostgresTOTPRepository) CountUnusedRecoveryCodes(ctx context.Context, userID string) (int, error) {
	if userID == "" {
		return 0, fmt.Errorf("userID cannot be empty")
	}

	var count int64
	result := r.db.WithContext(ctx).Model(&RecoveryCode{}).
		Where("user_id = ? AND used = false", userID).
		Count(&count)

	if result.Error != nil {
		return 0, fmt.Errorf("failed to count unused recovery codes: %w", result.Error)
	}

	return int(count), nil
}

// DeleteRecoveryCodes 删除恢复代码
func (r *PostgresTOTPRepository) DeleteRecoveryCodes(ctx context.Context, userID string) error {
	if userID == "" {
		return fmt.Errorf("userID cannot be empty")
	}

	result := r.db.WithContext(ctx).Where("user_id = ?", userID).Delete(&RecoveryCode{})
	if result.Error != nil {
		return fmt.Errorf("failed to delete recovery codes: %w", result.Error)
	}

	return nil
}

// LogValidation 记录验证日志
func (r *PostgresTOTPRepository) LogValidation(ctx context.Context, log *TOTPValidationLog) error {
	if log == nil {
		return fmt.Errorf("log cannot be nil")
	}

	if log.CreatedAt.IsZero() {
		log.CreatedAt = time.Now()
	}

	result := r.db.WithContext(ctx).Create(log)
	if result.Error != nil {
		return fmt.Errorf("failed to log validation: %w", result.Error)
	}

	return nil
}

// GetValidationLogs 获取验证日志
func (r *PostgresTOTPRepository) GetValidationLogs(ctx context.Context, userID string, limit int) ([]TOTPValidationLog, error) {
	if userID == "" {
		return nil, fmt.Errorf("userID cannot be empty")
	}

	if limit <= 0 {
		limit = 100 // 默认限制
	}

	var logs []TOTPValidationLog
	result := r.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Order("created_at DESC").
		Limit(limit).
		Find(&logs)

	if result.Error != nil {
		return nil, fmt.Errorf("failed to get validation logs: %w", result.Error)
	}

	return logs, nil
}

// GetFailedValidationCount 获取失败验证次数
func (r *PostgresTOTPRepository) GetFailedValidationCount(ctx context.Context, userID string, since int64) (int, error) {
	if userID == "" {
		return 0, fmt.Errorf("userID cannot be empty")
	}

	sinceTime := time.Unix(since, 0)
	var count int64
	result := r.db.WithContext(ctx).Model(&TOTPValidationLog{}).
		Where("user_id = ? AND success = false AND created_at >= ?", userID, sinceTime).
		Count(&count)

	if result.Error != nil {
		return 0, fmt.Errorf("failed to count failed validations: %w", result.Error)
	}

	return int(count), nil
}

// GetTOTPStatus 获取TOTP状态
func (r *PostgresTOTPRepository) GetTOTPStatus(ctx context.Context, userID string) (*TOTPStatus, error) {
	if userID == "" {
		return nil, fmt.Errorf("userID cannot be empty")
	}

	var userTOTP UserTOTP
	result := r.db.WithContext(ctx).Where("user_id = ?", userID).First(&userTOTP)
	if result.Error != nil {
		if result.Error == gorm.ErrRecordNotFound {
			// 用户未启用TOTP
			return &TOTPStatus{
				UserID:  userID,
				Enabled: false,
			}, nil
		}
		return nil, fmt.Errorf("failed to get TOTP status: %w", result.Error)
	}

	status := &TOTPStatus{
		UserID:           userTOTP.UserID,
		Enabled:          userTOTP.Enabled,
		BackupCodesCount: userTOTP.BackupCodesCount,
		LastUsedAt:       userTOTP.LastUsedAt,
		CreatedAt:        userTOTP.CreatedAt,
		UpdatedAt:        userTOTP.UpdatedAt,
	}

	return status, nil
}

// IsTOTPEnabled 检查TOTP是否启用
func (r *PostgresTOTPRepository) IsTOTPEnabled(ctx context.Context, userID string) (bool, error) {
	if userID == "" {
		return false, fmt.Errorf("userID cannot be empty")
	}

	var count int64
	result := r.db.WithContext(ctx).Model(&UserTOTP{}).
		Where("user_id = ? AND enabled = true", userID).
		Count(&count)

	if result.Error != nil {
		return false, fmt.Errorf("failed to check TOTP status: %w", result.Error)
	}

	return count > 0, nil
}

// GetTOTPUsers 获取TOTP用户列表
func (r *PostgresTOTPRepository) GetTOTPUsers(ctx context.Context, limit, offset int) ([]UserTOTP, error) {
	if limit <= 0 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}

	var users []UserTOTP
	result := r.db.WithContext(ctx).
		Order("created_at DESC").
		Limit(limit).
		Offset(offset).
		Find(&users)

	if result.Error != nil {
		return nil, fmt.Errorf("failed to get TOTP users: %w", result.Error)
	}

	return users, nil
}

// CountTOTPUsers 统计TOTP用户数量
func (r *PostgresTOTPRepository) CountTOTPUsers(ctx context.Context) (int64, error) {
	var count int64
	result := r.db.WithContext(ctx).Model(&UserTOTP{}).Count(&count)
	if result.Error != nil {
		return 0, fmt.Errorf("failed to count TOTP users: %w", result.Error)
	}

	return count, nil
}

// GetValidationLogsByDateRange 根据日期范围获取验证日志
func (r *PostgresTOTPRepository) GetValidationLogsByDateRange(ctx context.Context, userID string, startDate, endDate time.Time, limit int) ([]TOTPValidationLog, error) {
	if userID == "" {
		return nil, fmt.Errorf("userID cannot be empty")
	}

	if limit <= 0 {
		limit = 100
	}

	var logs []TOTPValidationLog
	result := r.db.WithContext(ctx).
		Where("user_id = ? AND created_at >= ? AND created_at <= ?", userID, startDate, endDate).
		Order("created_at DESC").
		Limit(limit).
		Find(&logs)

	if result.Error != nil {
		return nil, fmt.Errorf("failed to get validation logs by date range: %w", result.Error)
	}

	return logs, nil
}

// GetValidationStatsByUser 获取用户验证统计信息
func (r *PostgresTOTPRepository) GetValidationStatsByUser(ctx context.Context, userID string, days int) (*ValidationStats, error) {
	if userID == "" {
		return nil, fmt.Errorf("userID cannot be empty")
	}

	startDate := time.Now().AddDate(0, 0, -days)

	var stats ValidationStats
	stats.UserID = userID
	stats.Period = days

	// 统计总尝试次数
	if err := r.db.WithContext(ctx).Model(&TOTPValidationLog{}).
		Where("user_id = ? AND created_at >= ?", userID, startDate).
		Count(&stats.TotalAttempts).Error; err != nil {
		return nil, fmt.Errorf("failed to count total attempts: %w", err)
	}

	// 统计成功次数
	if err := r.db.WithContext(ctx).Model(&TOTPValidationLog{}).
		Where("user_id = ? AND created_at >= ? AND success = true", userID, startDate).
		Count(&stats.SuccessfulAttempts).Error; err != nil {
		return nil, fmt.Errorf("failed to count successful attempts: %w", err)
	}

	// 统计失败次数
	stats.FailedAttempts = stats.TotalAttempts - stats.SuccessfulAttempts

	// 统计TOTP验证次数
	if err := r.db.WithContext(ctx).Model(&TOTPValidationLog{}).
		Where("user_id = ? AND created_at >= ? AND validation_type = ?", userID, startDate, ValidationTypeTOTPCode).
		Count(&stats.TOTPAttempts).Error; err != nil {
		return nil, fmt.Errorf("failed to count TOTP attempts: %w", err)
	}

	// 统计恢复代码验证次数
	if err := r.db.WithContext(ctx).Model(&TOTPValidationLog{}).
		Where("user_id = ? AND created_at >= ? AND validation_type = ?", userID, startDate, ValidationTypeRecoveryCode).
		Count(&stats.RecoveryCodeAttempts).Error; err != nil {
		return nil, fmt.Errorf("failed to count recovery code attempts: %w", err)
	}

	// 计算成功率
	if stats.TotalAttempts > 0 {
		stats.SuccessRate = float64(stats.SuccessfulAttempts) / float64(stats.TotalAttempts) * 100
	}

	return &stats, nil
}

// GetSuspiciousActivities 获取可疑活动
func (r *PostgresTOTPRepository) GetSuspiciousActivities(ctx context.Context, userID string, hours int) ([]TOTPValidationLog, error) {
	if userID == "" {
		return nil, fmt.Errorf("userID cannot be empty")
	}

	since := time.Now().Add(-time.Duration(hours) * time.Hour)

	var logs []TOTPValidationLog
	result := r.db.WithContext(ctx).
		Where("user_id = ? AND success = false AND created_at >= ?", userID, since).
		Order("created_at DESC").
		Find(&logs)

	if result.Error != nil {
		return nil, fmt.Errorf("failed to get suspicious activities: %w", result.Error)
	}

	return logs, nil
}

// GetValidationsByIP 根据IP地址获取验证记录
func (r *PostgresTOTPRepository) GetValidationsByIP(ctx context.Context, clientIP string, hours int) ([]TOTPValidationLog, error) {
	if clientIP == "" {
		return nil, fmt.Errorf("clientIP cannot be empty")
	}

	since := time.Now().Add(-time.Duration(hours) * time.Hour)

	var logs []TOTPValidationLog
	result := r.db.WithContext(ctx).
		Where("client_ip = ? AND created_at >= ?", clientIP, since).
		Order("created_at DESC").
		Find(&logs)

	if result.Error != nil {
		return nil, fmt.Errorf("failed to get validations by IP: %w", result.Error)
	}

	return logs, nil
}

// GetFailedAttemptsFromIP 获取来自特定IP的失败尝试
func (r *PostgresTOTPRepository) GetFailedAttemptsFromIP(ctx context.Context, clientIP string, minutes int) (int, error) {
	if clientIP == "" {
		return 0, fmt.Errorf("clientIP cannot be empty")
	}

	since := time.Now().Add(-time.Duration(minutes) * time.Minute)

	var count int64
	result := r.db.WithContext(ctx).Model(&TOTPValidationLog{}).
		Where("client_ip = ? AND success = false AND created_at >= ?", clientIP, since).
		Count(&count)

	if result.Error != nil {
		return 0, fmt.Errorf("failed to count failed attempts from IP: %w", result.Error)
	}

	return int(count), nil
}

// GetTopFailedIPs 获取失败次数最多的IP地址
func (r *PostgresTOTPRepository) GetTopFailedIPs(ctx context.Context, hours int, limit int) ([]IPFailureStats, error) {
	since := time.Now().Add(-time.Duration(hours) * time.Hour)

	if limit <= 0 {
		limit = 10
	}

	var stats []IPFailureStats
	result := r.db.WithContext(ctx).
		Model(&TOTPValidationLog{}).
		Select("client_ip, COUNT(*) as failure_count, COUNT(DISTINCT user_id) as affected_users").
		Where("success = false AND created_at >= ? AND client_ip IS NOT NULL AND client_ip != ''", since).
		Group("client_ip").
		Having("COUNT(*) > 1").
		Order("failure_count DESC").
		Limit(limit).
		Scan(&stats)

	if result.Error != nil {
		return nil, fmt.Errorf("failed to get top failed IPs: %w", result.Error)
	}

	return stats, nil
}

// GetUserAgentStats 获取User-Agent统计
func (r *PostgresTOTPRepository) GetUserAgentStats(ctx context.Context, userID string, days int) ([]UserAgentStats, error) {
	if userID == "" {
		return nil, fmt.Errorf("userID cannot be empty")
	}

	startDate := time.Now().AddDate(0, 0, -days)

	var stats []UserAgentStats
	result := r.db.WithContext(ctx).
		Model(&TOTPValidationLog{}).
		Select("user_agent, COUNT(*) as usage_count, COUNT(CASE WHEN success = true THEN 1 END) as success_count").
		Where("user_id = ? AND created_at >= ? AND user_agent IS NOT NULL AND user_agent != ''", userID, startDate).
		Group("user_agent").
		Order("usage_count DESC").
		Scan(&stats)

	if result.Error != nil {
		return nil, fmt.Errorf("failed to get user agent stats: %w", result.Error)
	}

	return stats, nil
}

// CleanupOldLogs 清理旧的审计日志
func (r *PostgresTOTPRepository) CleanupOldLogs(ctx context.Context, retentionDays int) (int64, error) {
	if retentionDays <= 0 {
		return 0, fmt.Errorf("retentionDays must be positive")
	}

	cutoffDate := time.Now().AddDate(0, 0, -retentionDays)

	result := r.db.WithContext(ctx).
		Where("created_at < ?", cutoffDate).
		Delete(&TOTPValidationLog{})

	if result.Error != nil {
		return 0, fmt.Errorf("failed to cleanup old logs: %w", result.Error)
	}

	return result.RowsAffected, nil
}

// IPFailureStats IP失败统计
type IPFailureStats struct {
	ClientIP      string `json:"client_ip"`
	FailureCount  int64  `json:"failure_count"`
	AffectedUsers int64  `json:"affected_users"`
}

// UserAgentStats User-Agent统计
type UserAgentStats struct {
	UserAgent    string `json:"user_agent"`
	UsageCount   int64  `json:"usage_count"`
	SuccessCount int64  `json:"success_count"`
}

// GetRecentFailedAttempts 获取最近的失败尝试
func (r *PostgresTOTPRepository) GetRecentFailedAttempts(ctx context.Context, userID string, minutes int) ([]TOTPValidationLog, error) {
	if userID == "" {
		return nil, fmt.Errorf("userID cannot be empty")
	}

	since := time.Now().Add(-time.Duration(minutes) * time.Minute)

	var logs []TOTPValidationLog
	result := r.db.WithContext(ctx).
		Where("user_id = ? AND success = false AND created_at >= ?", userID, since).
		Order("created_at DESC").
		Find(&logs)

	if result.Error != nil {
		return nil, fmt.Errorf("failed to get recent failed attempts: %w", result.Error)
	}

	return logs, nil
}

// GetUniqueIPsForUser 获取用户使用的唯一IP地址
func (r *PostgresTOTPRepository) GetUniqueIPsForUser(ctx context.Context, userID string, days int) ([]string, error) {
	if userID == "" {
		return nil, fmt.Errorf("userID cannot be empty")
	}

	startDate := time.Now().AddDate(0, 0, -days)

	var ips []string
	result := r.db.WithContext(ctx).Model(&TOTPValidationLog{}).
		Select("DISTINCT client_ip").
		Where("user_id = ? AND created_at >= ? AND client_ip IS NOT NULL AND client_ip != ''", userID, startDate).
		Pluck("client_ip", &ips)

	if result.Error != nil {
		return nil, fmt.Errorf("failed to get unique IPs: %w", result.Error)
	}

	return ips, nil
}

// ValidationStats 验证统计信息
type ValidationStats struct {
	UserID               string  `json:"user_id"`
	Period               int     `json:"period_days"`
	TotalAttempts        int64   `json:"total_attempts"`
	SuccessfulAttempts   int64   `json:"successful_attempts"`
	FailedAttempts       int64   `json:"failed_attempts"`
	TOTPAttempts         int64   `json:"totp_attempts"`
	RecoveryCodeAttempts int64   `json:"recovery_code_attempts"`
	SuccessRate          float64 `json:"success_rate"`
}
