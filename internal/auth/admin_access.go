package auth

// AllowsAdminAccess applies the existing Admin permission convention, including
// explicitly open deployments and legacy empty-permission compatibility mode.
// It does not authenticate a request or establish a verified principal.
func AllowsAdminAccess(result *AuthResult, strict bool) bool {
	return authorizedAdmin(result, strict)
}
