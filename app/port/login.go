package port

// LoginSideEffect carries optional Set-Cookie data after a successful login
// when the "extend_30_days" flag is set. Moving this type here (P10) severs
// the port→services/auth dependency in port/auth.go.
type LoginSideEffect struct {
	RememberCookie string
}
