package security

import "context"

type Principal struct {
	Actor     string
	SessionID string
	Source    string
	RequestID string
}

type principalContextKey struct{}

func WithPrincipal(ctx context.Context, principal Principal) context.Context {
	return context.WithValue(ctx, principalContextKey{}, principal)
}

func PrincipalFromContext(ctx context.Context) Principal {
	principal, _ := ctx.Value(principalContextKey{}).(Principal)
	if principal.Actor == "" {
		principal.Actor = "system"
	}
	if principal.Source == "" {
		principal.Source = "internal"
	}
	return principal
}
