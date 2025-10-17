package persistence

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strconv"
	"time"
)

// PostgreSQLVersion represents a PostgreSQL version
type PostgreSQLVersion struct {
	Major int    `json:"major"`
	Minor int    `json:"minor"`
	Patch int    `json:"patch"`
	Full  string `json:"full"`
}

// FeatureCompatibility represents feature compatibility information
type FeatureCompatibility struct {
	PostgreSQLVersion   PostgreSQLVersion  `json:"postgresql_version"`
	SupportedFeatures   map[string]bool    `json:"supported_features"`
	UnsupportedFeatures []string           `json:"unsupported_features"`
	CompatibilityLevel  CompatibilityLevel `json:"compatibility_level"`
	UpgradePath         *UpgradePath       `json:"upgrade_path,omitempty"`
	LastChecked         time.Time          `json:"last_checked"`
}

// CompatibilityLevel represents the level of compatibility
type CompatibilityLevel string

const (
	CompatibilityFull    CompatibilityLevel = "full"
	CompatibilityPartial CompatibilityLevel = "partial"
	CompatibilityMinimal CompatibilityLevel = "minimal"
	CompatibilityNone    CompatibilityLevel = "none"
)

// UpgradePath represents the upgrade path information
type UpgradePath struct {
	IsUpgradeRequired    bool     `json:"is_upgrade_required"`
	CurrentVersion       string   `json:"current_version"`
	TargetVersion        string   `json:"target_version"`
	IntermediateVersions []string `json:"intermediate_versions,omitempty"`
	EstimatedDuration    string   `json:"estimated_duration"`
	RequiredSteps        []string `json:"required_steps"`
	RiskLevel            string   `json:"risk_level"`
}

// VersionCompatibilityChecker handles PostgreSQL version compatibility checking
type VersionCompatibilityChecker struct {
	config *VersionCompatibilityConfig
}

// VersionCompatibilityConfig configuration for version compatibility checking
type VersionCompatibilityConfig struct {
	RequiredVersion         string        `yaml:"required_version" json:"required_version"`
	CheckVersionOnStartup   bool          `yaml:"check_version_on_startup" json:"check_version_on_startup"`
	FeatureDetectionTimeout time.Duration `yaml:"feature_detection_timeout" json:"feature_detection_timeout"`
	StrictVersionCheck      bool          `yaml:"strict_version_check" json:"strict_version_check"`
}

// NewVersionCompatibilityChecker creates a new version compatibility checker
func NewVersionCompatibilityChecker(config *VersionCompatibilityConfig) *VersionCompatibilityChecker {
	if config == nil {
		config = &VersionCompatibilityConfig{
			RequiredVersion:         "18.0",
			CheckVersionOnStartup:   true,
			FeatureDetectionTimeout: 10 * time.Second,
			StrictVersionCheck:      true,
		}
	}

	return &VersionCompatibilityChecker{
		config: config,
	}
}

// CheckCompatibility checks PostgreSQL version compatibility
func (c *VersionCompatibilityChecker) CheckCompatibility(ctx context.Context, db *sql.DB) (*FeatureCompatibility, error) {
	// Create context with timeout
	timeoutCtx, cancel := context.WithTimeout(ctx, c.config.FeatureDetectionTimeout)
	defer cancel()

	// Get PostgreSQL version
	version, err := c.getPostgreSQLVersion(timeoutCtx, db)
	if err != nil {
		return nil, fmt.Errorf("failed to get PostgreSQL version: %w", err)
	}

	// Check supported features
	supportedFeatures, err := c.checkSupportedFeatures(timeoutCtx, db, version)
	if err != nil {
		return nil, fmt.Errorf("failed to check supported features: %w", err)
	}

	// Determine compatibility level
	compatibilityLevel := c.determineCompatibilityLevel(version, supportedFeatures)

	// Generate upgrade path if needed
	var upgradePath *UpgradePath
	if c.isUpgradeRequired(version) {
		upgradePath = c.generateUpgradePath(version)
	}

	// Get unsupported features
	unsupportedFeatures := c.getUnsupportedFeatures(supportedFeatures)

	return &FeatureCompatibility{
		PostgreSQLVersion:   *version,
		SupportedFeatures:   supportedFeatures,
		UnsupportedFeatures: unsupportedFeatures,
		CompatibilityLevel:  compatibilityLevel,
		UpgradePath:         upgradePath,
		LastChecked:         time.Now(),
	}, nil
}

// getPostgreSQLVersion extracts PostgreSQL version information
func (c *VersionCompatibilityChecker) getPostgreSQLVersion(ctx context.Context, db *sql.DB) (*PostgreSQLVersion, error) {
	var versionString string
	err := db.QueryRowContext(ctx, "SELECT version()").Scan(&versionString)
	if err != nil {
		return nil, fmt.Errorf("failed to query version: %w", err)
	}

	return c.parseVersion(versionString)
}

// parseVersion parses PostgreSQL version string
func (c *VersionCompatibilityChecker) parseVersion(versionString string) (*PostgreSQLVersion, error) {
	// Extract version number using regex
	re := regexp.MustCompile(`PostgreSQL (\d+)\.(\d+)(?:\.(\d+))?`)
	matches := re.FindStringSubmatch(versionString)

	if len(matches) < 3 {
		return nil, fmt.Errorf("unable to parse PostgreSQL version: %s", versionString)
	}

	major, err := strconv.Atoi(matches[1])
	if err != nil {
		return nil, fmt.Errorf("invalid major version: %s", matches[1])
	}

	minor, err := strconv.Atoi(matches[2])
	if err != nil {
		return nil, fmt.Errorf("invalid minor version: %s", matches[2])
	}

	patch := 0
	if len(matches) > 3 && matches[3] != "" {
		patch, err = strconv.Atoi(matches[3])
		if err != nil {
			return nil, fmt.Errorf("invalid patch version: %s", matches[3])
		}
	}

	return &PostgreSQLVersion{
		Major: major,
		Minor: minor,
		Patch: patch,
		Full:  fmt.Sprintf("%d.%d.%d", major, minor, patch),
	}, nil
}

// checkSupportedFeatures checks which PostgreSQL 18 features are supported
func (c *VersionCompatibilityChecker) checkSupportedFeatures(ctx context.Context, db *sql.DB, version *PostgreSQLVersion) (map[string]bool, error) {
	features := make(map[string]bool)

	// Define feature checks
	featureChecks := map[string]func(context.Context, *sql.DB, *PostgreSQLVersion) bool{
		"async_io":                c.checkAsyncIOSupport,
		"skip_scan":               c.checkSkipScanSupport,
		"virtual_columns":         c.checkVirtualColumnsSupport,
		"uuidv7":                  c.checkUUIDv7Support,
		"returning_old_new":       c.checkReturningOldNewSupport,
		"enhanced_monitoring":     c.checkEnhancedMonitoringSupport,
		"security_features":       c.checkSecurityFeaturesSupport,
		"page_checksums":          c.checkPageChecksumsSupport,
		"parallel_index_build":    c.checkParallelIndexBuildSupport,
		"oauth_auth":              c.checkOAuthAuthSupport,
		"tls13":                   c.checkTLS13Support,
		"parallel_upgrade":        c.checkParallelUpgradeSupport,
		"directory_swap":          c.checkDirectorySwapSupport,
		"proactive_page_freezing": c.checkProactivePageFreezingSupport,
	}

	// Check each feature
	for featureName, checkFunc := range featureChecks {
		features[featureName] = checkFunc(ctx, db, version)
	}

	return features, nil
}

// Feature check functions
func (c *VersionCompatibilityChecker) checkAsyncIOSupport(ctx context.Context, db *sql.DB, version *PostgreSQLVersion) bool {
	if version.Major < 18 {
		return false
	}

	// Try to check if io_method parameter exists
	var exists bool
	err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM pg_settings WHERE name = 'io_method')").Scan(&exists)
	return err == nil && exists
}

func (c *VersionCompatibilityChecker) checkSkipScanSupport(ctx context.Context, db *sql.DB, version *PostgreSQLVersion) bool {
	return version.Major >= 18
}

func (c *VersionCompatibilityChecker) checkVirtualColumnsSupport(ctx context.Context, db *sql.DB, version *PostgreSQLVersion) bool {
	return version.Major >= 18
}

func (c *VersionCompatibilityChecker) checkUUIDv7Support(ctx context.Context, db *sql.DB, version *PostgreSQLVersion) bool {
	if version.Major < 18 {
		return false
	}

	// Try to call uuidv7() function
	var uuid string
	err := db.QueryRowContext(ctx, "SELECT uuidv7()").Scan(&uuid)
	return err == nil && uuid != ""
}

func (c *VersionCompatibilityChecker) checkReturningOldNewSupport(ctx context.Context, db *sql.DB, version *PostgreSQLVersion) bool {
	return version.Major >= 18
}

func (c *VersionCompatibilityChecker) checkEnhancedMonitoringSupport(ctx context.Context, db *sql.DB, version *PostgreSQLVersion) bool {
	if version.Major < 18 {
		return false
	}

	// Check if pg_stat_checkpointer has new columns
	var exists bool
	err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM information_schema.columns WHERE table_name = 'pg_stat_checkpointer' AND column_name = 'slru_written')").Scan(&exists)
	return err == nil && exists
}

func (c *VersionCompatibilityChecker) checkSecurityFeaturesSupport(ctx context.Context, db *sql.DB, version *PostgreSQLVersion) bool {
	if version.Major < 18 {
		return false
	}

	// Check if SHA256crypt is available
	var exists bool
	err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM pg_proc WHERE proname = 'crypt' AND pronargs = 2)").Scan(&exists)
	return err == nil && exists
}

func (c *VersionCompatibilityChecker) checkPageChecksumsSupport(ctx context.Context, db *sql.DB, version *PostgreSQLVersion) bool {
	// Page checksums are available in PostgreSQL 9.3+
	return version.Major >= 9 || (version.Major == 9 && version.Minor >= 3)
}

func (c *VersionCompatibilityChecker) checkParallelIndexBuildSupport(ctx context.Context, db *sql.DB, version *PostgreSQLVersion) bool {
	// Parallel index builds are available in PostgreSQL 11+
	return version.Major >= 11
}

func (c *VersionCompatibilityChecker) checkOAuthAuthSupport(ctx context.Context, db *sql.DB, version *PostgreSQLVersion) bool {
	return version.Major >= 18
}

func (c *VersionCompatibilityChecker) checkTLS13Support(ctx context.Context, db *sql.DB, version *PostgreSQLVersion) bool {
	if version.Major < 18 {
		return false
	}

	// Check if ssl_tls13_ciphers parameter exists
	var exists bool
	err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM pg_settings WHERE name = 'ssl_tls13_ciphers')").Scan(&exists)
	return err == nil && exists
}

func (c *VersionCompatibilityChecker) checkParallelUpgradeSupport(ctx context.Context, db *sql.DB, version *PostgreSQLVersion) bool {
	return version.Major >= 18
}

func (c *VersionCompatibilityChecker) checkDirectorySwapSupport(ctx context.Context, db *sql.DB, version *PostgreSQLVersion) bool {
	return version.Major >= 18
}

func (c *VersionCompatibilityChecker) checkProactivePageFreezingSupport(ctx context.Context, db *sql.DB, version *PostgreSQLVersion) bool {
	return version.Major >= 18
}

// determineCompatibilityLevel determines the overall compatibility level
func (c *VersionCompatibilityChecker) determineCompatibilityLevel(version *PostgreSQLVersion, features map[string]bool) CompatibilityLevel {
	// 强制要求PostgreSQL 18
	if version.Major != 18 {
		return CompatibilityNone
	}

	// PostgreSQL 18版本，检查特性支持情况
	supportedCount := 0
	totalCount := len(features)

	for _, supported := range features {
		if supported {
			supportedCount++
		}
	}

	supportedRatio := float64(supportedCount) / float64(totalCount)

	if supportedRatio >= 0.9 {
		return CompatibilityFull
	} else if supportedRatio >= 0.7 {
		return CompatibilityPartial
	} else {
		return CompatibilityMinimal
	}
}

// isVersionGreaterOrEqual checks if version1 >= version2
func (c *VersionCompatibilityChecker) isVersionGreaterOrEqual(version1, version2 *PostgreSQLVersion) bool {
	if version1.Major > version2.Major {
		return true
	}
	if version1.Major < version2.Major {
		return false
	}

	if version1.Minor > version2.Minor {
		return true
	}
	if version1.Minor < version2.Minor {
		return false
	}

	return version1.Patch >= version2.Patch
}

// isUpgradeRequired checks if an upgrade is required
func (c *VersionCompatibilityChecker) isUpgradeRequired(version *PostgreSQLVersion) bool {
	// 强制要求PostgreSQL 18，任何非18版本都需要升级
	return version.Major != 18
}

// generateUpgradePath generates an upgrade path
func (c *VersionCompatibilityChecker) generateUpgradePath(currentVersion *PostgreSQLVersion) *UpgradePath {
	upgradePath := &UpgradePath{
		IsUpgradeRequired: true,
		CurrentVersion:    currentVersion.Full,
		TargetVersion:     c.config.RequiredVersion,
		RequiredSteps:     []string{},
		RiskLevel:         "high",
	}

	// 强制升级到PostgreSQL 18
	if currentVersion.Major < 18 {
		// 根据当前版本确定升级路径
		if currentVersion.Major < 16 {
			upgradePath.IntermediateVersions = []string{"16.0", "17.0"}
			upgradePath.EstimatedDuration = "4-8 hours"
			upgradePath.RiskLevel = "very_high"
		} else if currentVersion.Major < 17 {
			upgradePath.IntermediateVersions = []string{"17.0"}
			upgradePath.EstimatedDuration = "2-4 hours"
			upgradePath.RiskLevel = "high"
		} else if currentVersion.Major == 17 {
			upgradePath.EstimatedDuration = "1-2 hours"
			upgradePath.RiskLevel = "medium"
		}
	} else if currentVersion.Major > 18 {
		// 不支持降级
		upgradePath.EstimatedDuration = "N/A"
		upgradePath.RiskLevel = "unsupported"
		upgradePath.RequiredSteps = []string{
			"Downgrade is not supported",
			"Please use PostgreSQL 18.x",
		}
		return upgradePath
	}

	// 标准升级步骤
	upgradePath.RequiredSteps = []string{
		"CRITICAL: This application requires PostgreSQL 18",
		"Backup current database completely",
		"Stop all application services",
		"Install PostgreSQL 18",
		"Run pg_upgrade with --check first",
		"Perform actual upgrade to PostgreSQL 18",
		"Update all configuration files",
		"Restart services and verify functionality",
		"Test all PostgreSQL 18 specific features",
	}

	return upgradePath
}

// getUnsupportedFeatures returns a list of unsupported features
func (c *VersionCompatibilityChecker) getUnsupportedFeatures(features map[string]bool) []string {
	var unsupported []string

	for feature, supported := range features {
		if !supported {
			unsupported = append(unsupported, feature)
		}
	}

	return unsupported
}

// ValidateUpgradePath validates if the upgrade path is feasible
func (c *VersionCompatibilityChecker) ValidateUpgradePath(ctx context.Context, db *sql.DB) (*UpgradeValidation, error) {
	compatibility, err := c.CheckCompatibility(ctx, db)
	if err != nil {
		return nil, fmt.Errorf("failed to check compatibility: %w", err)
	}

	validation := &UpgradeValidation{
		IsValid:            true,
		ValidationErrors:   []string{},
		ValidationWarnings: []string{},
		PrerequisitesMet:   true,
		EstimatedDowntime:  "1-2 hours",
	}

	// Check prerequisites
	if compatibility.PostgreSQLVersion.Major < 14 {
		validation.IsValid = false
		validation.PrerequisitesMet = false
		validation.ValidationErrors = append(validation.ValidationErrors,
			"PostgreSQL version must be at least 14.0 for upgrade to 18.0")
	}

	// Check disk space (simplified check)
	var dataSize int64
	err = db.QueryRowContext(ctx, "SELECT pg_database_size(current_database())").Scan(&dataSize)
	if err == nil && dataSize > 100*1024*1024*1024 { // > 100GB
		validation.ValidationWarnings = append(validation.ValidationWarnings,
			"Large database detected. Consider using --jobs flag for parallel upgrade")
		validation.EstimatedDowntime = "4-8 hours"
	}

	return validation, nil
}

// UpgradeValidation represents upgrade validation results
type UpgradeValidation struct {
	IsValid            bool     `json:"is_valid"`
	ValidationErrors   []string `json:"validation_errors"`
	ValidationWarnings []string `json:"validation_warnings"`
	PrerequisitesMet   bool     `json:"prerequisites_met"`
	EstimatedDowntime  string   `json:"estimated_downtime"`
}

// EnableGracefulDegradation enables graceful degradation for unsupported features
func (c *VersionCompatibilityChecker) EnableGracefulDegradation(features map[string]bool) *GracefulDegradationConfig {
	config := &GracefulDegradationConfig{
		FallbackStrategies: make(map[string]string),
		DisabledFeatures:   []string{},
	}

	for feature, supported := range features {
		if !supported {
			config.DisabledFeatures = append(config.DisabledFeatures, feature)

			// Define fallback strategies
			switch feature {
			case "async_io":
				config.FallbackStrategies[feature] = "Use synchronous I/O operations"
			case "skip_scan":
				config.FallbackStrategies[feature] = "Use traditional index scans"
			case "virtual_columns":
				config.FallbackStrategies[feature] = "Use computed columns in application layer"
			case "uuidv7":
				config.FallbackStrategies[feature] = "Use gen_random_uuid() instead"
			case "returning_old_new":
				config.FallbackStrategies[feature] = "Use separate SELECT queries"
			default:
				config.FallbackStrategies[feature] = "Feature disabled"
			}
		}
	}

	return config
}

// GracefulDegradationConfig represents graceful degradation configuration
type GracefulDegradationConfig struct {
	FallbackStrategies map[string]string `json:"fallback_strategies"`
	DisabledFeatures   []string          `json:"disabled_features"`
}
