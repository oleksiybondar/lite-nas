package auth

import authcontract "lite-nas/shared/contracts/auth"

// MFAInput validates OTP settings at the HTTP boundary.
type MFAInput struct {
	Authorization     string `header:"Authorization"`
	AccessTokenCookie string `cookie:"lite-nas-at"`
	Body              struct {
		Action   string `json:"action" enum:"status,start,confirm,disable"`
		Password string `json:"password,omitempty" maxLength:"4096"`
		Code     string `json:"code,omitempty" pattern:"^[0-9]{6}$"`
	}
}

// MFAOutput carries the settings result without caching a provisioning key.
type MFAOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         authcontract.MFAResponse
}
