// Package domain contains the RBAC context domain layer
// 
// This package implements the Role-Based Access Control (RBAC) domain model
// including Role, Permission, and UserRole aggregates, along with their
// associated value objects, events, and repository interfaces.
//
// Key aggregates:
// - Role: Represents a role that can be assigned to users
// - Permission: Represents a specific permission for a resource and action
// - UserRole: Represents the assignment of a role to a user
//
// The domain layer is independent of infrastructure concerns and focuses
// on business rules and domain logic for RBAC operations.
package domain
