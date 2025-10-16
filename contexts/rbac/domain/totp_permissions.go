package domain

// TOTPPermissionCodes TOTP权限代码常量
var TOTPPermissionCodes = []string{
	"totp:enable",
	"totp:disable",
	"totp:manage_others",
	"totp:view_status",
}

// GetTOTPPermissionCodes 获取所有TOTP权限代码
func GetTOTPPermissionCodes() []string {
	return TOTPPermissionCodes
}

// IsTOTPPermission 检查权限代码是否为TOTP相关权限
func IsTOTPPermission(code string) bool {
	for _, totpCode := range TOTPPermissionCodes {
		if code == totpCode {
			return true
		}
	}
	return false
}
