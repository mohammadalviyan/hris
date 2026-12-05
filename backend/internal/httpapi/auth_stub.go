package httpapi

import (
	"context"
	"net/http"
)

// Temporary stubs for the HRIS-004 auth endpoints: the contract lands
// first so the frontend can build against it, and internal/auth replaces
// these handlers. Each answers 501 problem+json.

func errNotImplemented() *Error {
	return &Error{
		Status: http.StatusNotImplemented,
		Type:   "urn:hris:problem:not-implemented",
		Title:  "Belum tersedia",
		Detail: "Endpoint ini belum diimplementasikan.",
	}
}

func (Server) GetAuthTenant(context.Context, GetAuthTenantRequestObject) (GetAuthTenantResponseObject, error) {
	return nil, errNotImplemented()
}

func (Server) Login(context.Context, LoginRequestObject) (LoginResponseObject, error) {
	return nil, errNotImplemented()
}

func (Server) VerifyTwoFactor(context.Context, VerifyTwoFactorRequestObject) (VerifyTwoFactorResponseObject, error) {
	return nil, errNotImplemented()
}

func (Server) SetupTwoFactor(context.Context, SetupTwoFactorRequestObject) (SetupTwoFactorResponseObject, error) {
	return nil, errNotImplemented()
}

func (Server) EnableTwoFactor(context.Context, EnableTwoFactorRequestObject) (EnableTwoFactorResponseObject, error) {
	return nil, errNotImplemented()
}

func (Server) RegenerateRecoveryCodes(context.Context, RegenerateRecoveryCodesRequestObject) (RegenerateRecoveryCodesResponseObject, error) {
	return nil, errNotImplemented()
}

func (Server) Logout(context.Context, LogoutRequestObject) (LogoutResponseObject, error) {
	return nil, errNotImplemented()
}

func (Server) GetMe(context.Context, GetMeRequestObject) (GetMeResponseObject, error) {
	return nil, errNotImplemented()
}

func (Server) ForgotPassword(context.Context, ForgotPasswordRequestObject) (ForgotPasswordResponseObject, error) {
	return nil, errNotImplemented()
}

func (Server) ResetPassword(context.Context, ResetPasswordRequestObject) (ResetPasswordResponseObject, error) {
	return nil, errNotImplemented()
}
