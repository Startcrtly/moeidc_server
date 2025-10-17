package persistence

import (
	"context"
	"fmt"
	"time"
)

// PostgreSQL18VersionService handles PostgreSQL 18 version compatibility and upgrade management
type PostgreSQL18VersionService struct {
	database             PostgreSQL18Database
	compatibilityChecker *VersionCompatibilityChecker
	config               *VersionCompatibilityConfig
}

// NewPostgreSQL18VersionService creates a new version service
func NewPostgreSQL18VersionService(database PostgreSQL18Database, config *VersionCompatibilityConfig) *PostgreSQL18VersionService {
	if config == nil {
		config = &VersionCompatibilityConfig{
			RequiredVersion:         "18.0",
			CheckVersionOnStartup:   true,
			FeatureDetectionTimeout: 10 * time.Second,
			StrictVersionCheck:      true,
		}
	}

	return &PostgreSQL18VersionService{
		database:             database,
		compatibilityChecker: NewVersionCompatibilityChecker(config),
		config:               config,
	}
}

// InitializeWithVersionCheck initializes the database with version compatibility checking
func (s *PostgreSQL18VersionService) InitializeWithVersionCheck(ctx context.Context) error {
	// Check version compatibility
	compatibility, err := s.database.CheckVersionCompatibility(ctx)
	if err != nil {
		return fmt.Errorf("failed to check version compatibility: %w", err)
	}

	// 强制要求PostgreSQL 18
	if compatibility.PostgreSQLVersion.Major != 18 {
		return s.handleIncompatibleVersion(ctx, compatibility)
	}

	// PostgreSQL 18版本，检查特性支持
	switch compatibility.CompatibilityLevel {
	case CompatibilityFull:
		return s.initializeFullCompatibility(ctx, compatibility)
	case CompatibilityPartial, CompatibilityMinimal:
		return s.initializePartialCompatibility(ctx, compatibility)
	default:
		return fmt.Errorf("PostgreSQL 18 detected but compatibility level is %s", compatibility.CompatibilityLevel)
	}
}

// handleIncompatibleVersion handles incompatible PostgreSQL versions
func (s *PostgreSQL18VersionService) handleIncompatibleVersion(ctx context.Context, compatibility *FeatureCompatibility) error {
	version := compatibility.PostgreSQLVersion

	errorMsg := fmt.Sprintf("CRITICAL: PostgreSQL 18 is required, but found PostgreSQL %s", version.Full)

	if compatibility.UpgradePath != nil {
		errorMsg += "\n\nUpgrade Required:"
		errorMsg += fmt.Sprintf("\n  Current Version: %s", compatibility.UpgradePath.CurrentVersion)
		errorMsg += "\n  Required Version: PostgreSQL 18.x"
		errorMsg += fmt.Sprintf("\n  Estimated Duration: %s", compatibility.UpgradePath.EstimatedDuration)
		errorMsg += fmt.Sprintf("\n  Risk Level: %s", compatibility.UpgradePath.RiskLevel)

		if len(compatibility.UpgradePath.RequiredSteps) > 0 {
			errorMsg += "\n\nRequired Steps:"
			for i, step := range compatibility.UpgradePath.RequiredSteps {
				errorMsg += fmt.Sprintf("\n  %d. %s", i+1, step)
			}
		}
	}

	errorMsg += "\n\nThis application is designed specifically for PostgreSQL 18 and cannot run on other versions."

	return fmt.Errorf("%s", errorMsg)
}

// initializeFullCompatibility handles full compatibility initialization
func (s *PostgreSQL18VersionService) initializeFullCompatibility(ctx context.Context, compatibility *FeatureCompatibility) error {
	fmt.Printf("PostgreSQL %s detected with full PostgreSQL 18 compatibility\n", compatibility.PostgreSQLVersion.Full)
	fmt.Printf("All PostgreSQL 18 features are available and supported\n")

	return nil
}

// initializePartialCompatibility handles partial compatibility initialization
func (s *PostgreSQL18VersionService) initializePartialCompatibility(ctx context.Context, compatibility *FeatureCompatibility) error {
	fmt.Printf("PostgreSQL %s detected with partial PostgreSQL 18 feature support\n", compatibility.PostgreSQLVersion.Full)

	if len(compatibility.UnsupportedFeatures) > 0 {
		fmt.Printf("WARNING: Some PostgreSQL 18 features are not available: %v\n", compatibility.UnsupportedFeatures)
		fmt.Printf("This may affect application functionality. Please check your PostgreSQL 18 installation.\n")
	}

	// 对于PostgreSQL 18，我们期望所有特性都可用
	// 如果有不支持的特性，记录警告但继续运行
	fmt.Printf("Continuing with available PostgreSQL 18 features...\n")

	return nil
}

// GetCompatibilityReport generates a detailed compatibility report
func (s *PostgreSQL18VersionService) GetCompatibilityReport(ctx context.Context) (*CompatibilityReport, error) {
	compatibility, err := s.database.CheckVersionCompatibility(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to check compatibility: %w", err)
	}

	upgradeValidation, err := s.database.ValidateUpgradePath(ctx)
	if err != nil {
		// Don't fail if upgrade validation fails
		upgradeValidation = &UpgradeValidation{
			IsValid:           false,
			ValidationErrors:  []string{fmt.Sprintf("Upgrade validation failed: %v", err)},
			PrerequisitesMet:  false,
			EstimatedDowntime: "unknown",
		}
	}

	report := &CompatibilityReport{
		Compatibility:     compatibility,
		UpgradeValidation: upgradeValidation,
		Recommendations:   s.generateRecommendations(compatibility, upgradeValidation),
		GeneratedAt:       time.Now(),
	}

	return report, nil
}

// generateRecommendations generates recommendations based on compatibility
func (s *PostgreSQL18VersionService) generateRecommendations(compatibility *FeatureCompatibility, validation *UpgradeValidation) []string {
	var recommendations []string

	switch compatibility.CompatibilityLevel {
	case CompatibilityFull:
		recommendations = append(recommendations, "All PostgreSQL 18 features are available and supported")

	case CompatibilityPartial:
		recommendations = append(recommendations, "Consider upgrading to PostgreSQL 18 for full feature support")
		if len(compatibility.UnsupportedFeatures) > 0 {
			recommendations = append(recommendations,
				fmt.Sprintf("Enable graceful degradation for unsupported features: %v", compatibility.UnsupportedFeatures))
		}

	case CompatibilityMinimal:
		recommendations = append(recommendations, "Upgrade to PostgreSQL 18 is strongly recommended")
		recommendations = append(recommendations, "Current version provides minimal feature support")

	case CompatibilityNone:
		recommendations = append(recommendations, "Immediate upgrade required - current version is not supported")
		if compatibility.UpgradePath != nil {
			recommendations = append(recommendations,
				fmt.Sprintf("Follow upgrade path: %v", compatibility.UpgradePath.RequiredSteps))
		}
	}

	// Add upgrade-specific recommendations
	if validation != nil && !validation.IsValid {
		recommendations = append(recommendations, "Address upgrade validation errors before proceeding")
		for _, err := range validation.ValidationErrors {
			recommendations = append(recommendations, fmt.Sprintf("  - %s", err))
		}
	}

	if validation != nil && len(validation.ValidationWarnings) > 0 {
		recommendations = append(recommendations, "Consider the following warnings:")
		for _, warning := range validation.ValidationWarnings {
			recommendations = append(recommendations, fmt.Sprintf("  - %s", warning))
		}
	}

	return recommendations
}

// PerformUpgradeValidation performs comprehensive upgrade validation
func (s *PostgreSQL18VersionService) PerformUpgradeValidation(ctx context.Context) (*UpgradeValidation, error) {
	return s.database.ValidateUpgradePath(ctx)
}

// CompatibilityReport represents a comprehensive compatibility report
type CompatibilityReport struct {
	Compatibility     *FeatureCompatibility `json:"compatibility"`
	UpgradeValidation *UpgradeValidation    `json:"upgrade_validation"`
	Recommendations   []string              `json:"recommendations"`
	GeneratedAt       time.Time             `json:"generated_at"`
}

// IsUpgradeRecommended checks if an upgrade is recommended
func (r *CompatibilityReport) IsUpgradeRecommended() bool {
	return r.Compatibility.CompatibilityLevel != CompatibilityFull
}

// IsUpgradeRequired checks if an upgrade is required
func (r *CompatibilityReport) IsUpgradeRequired() bool {
	return r.Compatibility.CompatibilityLevel == CompatibilityNone
}

// GetUpgradeEstimate returns upgrade time estimate
func (r *CompatibilityReport) GetUpgradeEstimate() string {
	if r.Compatibility.UpgradePath != nil {
		return r.Compatibility.UpgradePath.EstimatedDuration
	}
	if r.UpgradeValidation != nil {
		return r.UpgradeValidation.EstimatedDowntime
	}
	return "unknown"
}
