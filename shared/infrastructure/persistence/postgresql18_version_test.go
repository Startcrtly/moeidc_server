package persistence

import (
	"context"
	"testing"
	"time"
)

func TestVersionCompatibilityChecker_PostgreSQL18Required(t *testing.T) {
	config := &VersionCompatibilityConfig{
		RequiredVersion:         "18.0",
		CheckVersionOnStartup:   true,
		FeatureDetectionTimeout: 10 * time.Second,
		StrictVersionCheck:      true,
	}

	checker := NewVersionCompatibilityChecker(config)

	tests := []struct {
		name          string
		versionString string
		expectedLevel CompatibilityLevel
		shouldFail    bool
	}{
		{
			name:          "PostgreSQL 18.0 - Full Compatibility",
			versionString: "PostgreSQL 18.0 on x86_64-pc-linux-gnu",
			expectedLevel: CompatibilityFull,
			shouldFail:    false,
		},
		{
			name:          "PostgreSQL 18.1 - Full Compatibility",
			versionString: "PostgreSQL 18.1 on x86_64-pc-linux-gnu",
			expectedLevel: CompatibilityFull,
			shouldFail:    false,
		},
		{
			name:          "PostgreSQL 17.0 - No Compatibility",
			versionString: "PostgreSQL 17.0 on x86_64-pc-linux-gnu",
			expectedLevel: CompatibilityNone,
			shouldFail:    true,
		},
		{
			name:          "PostgreSQL 16.0 - No Compatibility",
			versionString: "PostgreSQL 16.0 on x86_64-pc-linux-gnu",
			expectedLevel: CompatibilityNone,
			shouldFail:    true,
		},
		{
			name:          "PostgreSQL 15.0 - No Compatibility",
			versionString: "PostgreSQL 15.0 on x86_64-pc-linux-gnu",
			expectedLevel: CompatibilityNone,
			shouldFail:    true,
		},
		{
			name:          "PostgreSQL 19.0 - No Compatibility (Future Version)",
			versionString: "PostgreSQL 19.0 on x86_64-pc-linux-gnu",
			expectedLevel: CompatibilityNone,
			shouldFail:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Parse version
			version, err := checker.parseVersion(tt.versionString)
			if err != nil {
				t.Fatalf("Failed to parse version: %v", err)
			}

			// Create mock supported features (all supported for PostgreSQL 18)
			supportedFeatures := map[string]bool{
				"async_io":                version.Major == 18,
				"skip_scan":               version.Major == 18,
				"virtual_columns":         version.Major == 18,
				"uuidv7":                  version.Major == 18,
				"returning_old_new":       version.Major == 18,
				"enhanced_monitoring":     version.Major == 18,
				"security_features":       version.Major == 18,
				"page_checksums":          version.Major >= 9,
				"parallel_index_build":    version.Major >= 11,
				"oauth_auth":              version.Major == 18,
				"tls13":                   version.Major == 18,
				"parallel_upgrade":        version.Major == 18,
				"directory_swap":          version.Major == 18,
				"proactive_page_freezing": version.Major == 18,
			}

			// Determine compatibility level
			compatibilityLevel := checker.determineCompatibilityLevel(version, supportedFeatures)

			// Verify expected compatibility level
			if compatibilityLevel != tt.expectedLevel {
				t.Errorf("Expected compatibility level %s, got %s", tt.expectedLevel, compatibilityLevel)
			}

			// Check if upgrade is required
			upgradeRequired := checker.isUpgradeRequired(version)
			if tt.shouldFail && !upgradeRequired {
				t.Errorf("Expected upgrade to be required for version %s", version.Full)
			}
			if !tt.shouldFail && upgradeRequired {
				t.Errorf("Expected upgrade NOT to be required for version %s", version.Full)
			}

			// For non-PostgreSQL 18 versions, verify upgrade path
			if version.Major != 18 {
				upgradePath := checker.generateUpgradePath(version)
				if upgradePath == nil {
					t.Errorf("Expected upgrade path for version %s", version.Full)
				} else {
					if !upgradePath.IsUpgradeRequired {
						t.Errorf("Expected IsUpgradeRequired to be true for version %s", version.Full)
					}
					if upgradePath.TargetVersion != config.RequiredVersion {
						t.Errorf("Expected target version %s, got %s", config.RequiredVersion, upgradePath.TargetVersion)
					}
				}
			}
		})
	}
}

func TestVersionCompatibilityChecker_StrictVersionCheck(t *testing.T) {
	checker := NewVersionCompatibilityChecker(nil) // Use default config

	// Test that only PostgreSQL 18 is accepted
	testCases := []struct {
		major    int
		expected CompatibilityLevel
	}{
		{14, CompatibilityNone},
		{15, CompatibilityNone},
		{16, CompatibilityNone},
		{17, CompatibilityNone},
		{18, CompatibilityFull}, // Only this should be accepted
		{19, CompatibilityNone},
	}

	for _, tc := range testCases {
		version := &PostgreSQLVersion{
			Major: tc.major,
			Minor: 0,
			Patch: 0,
			Full:  "test",
		}

		// Mock all features as supported
		features := map[string]bool{
			"async_io":                true,
			"skip_scan":               true,
			"virtual_columns":         true,
			"uuidv7":                  true,
			"returning_old_new":       true,
			"enhanced_monitoring":     true,
			"security_features":       true,
			"page_checksums":          true,
			"parallel_index_build":    true,
			"oauth_auth":              true,
			"tls13":                   true,
			"parallel_upgrade":        true,
			"directory_swap":          true,
			"proactive_page_freezing": true,
		}

		level := checker.determineCompatibilityLevel(version, features)
		if level != tc.expected {
			t.Errorf("PostgreSQL %d: expected %s, got %s", tc.major, tc.expected, level)
		}
	}
}

func TestPostgreSQL18VersionService_StrictMode(t *testing.T) {
	config := &VersionCompatibilityConfig{
		RequiredVersion:         "18.0",
		CheckVersionOnStartup:   true,
		FeatureDetectionTimeout: 10 * time.Second,
		StrictVersionCheck:      true,
	}

	service := &PostgreSQL18VersionService{
		config: config,
	}

	// Test handleIncompatibleVersion
	compatibility := &FeatureCompatibility{
		PostgreSQLVersion: PostgreSQLVersion{
			Major: 17,
			Minor: 0,
			Patch: 0,
			Full:  "17.0.0",
		},
		CompatibilityLevel: CompatibilityNone,
		UpgradePath: &UpgradePath{
			IsUpgradeRequired: true,
			CurrentVersion:    "17.0.0",
			TargetVersion:     "18.0",
			EstimatedDuration: "1-2 hours",
			RiskLevel:         "medium",
			RequiredSteps: []string{
				"CRITICAL: This application requires PostgreSQL 18",
				"Backup current database completely",
				"Install PostgreSQL 18",
			},
		},
	}

	ctx := context.Background()
	err := service.handleIncompatibleVersion(ctx, compatibility)

	if err == nil {
		t.Error("Expected error for incompatible version, got nil")
	}

	errorMsg := err.Error()
	if !contains(errorMsg, "CRITICAL: PostgreSQL 18 is required") {
		t.Errorf("Expected critical error message, got: %s", errorMsg)
	}

	if !contains(errorMsg, "PostgreSQL 17.0.0") {
		t.Errorf("Expected current version in error message, got: %s", errorMsg)
	}

	if !contains(errorMsg, "Required Version: PostgreSQL 18.x") {
		t.Errorf("Expected required version in error message, got: %s", errorMsg)
	}
}

// Helper function to check if string contains substring
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(substr) == 0 ||
		(len(s) > len(substr) && (s[:len(substr)] == substr || s[len(s)-len(substr):] == substr ||
			containsAt(s, substr))))
}

func containsAt(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
