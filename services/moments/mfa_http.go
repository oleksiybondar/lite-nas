package main

import authcontract "lite-nas/shared/contracts/auth"

// mfaInput validates OTP settings at the HTTP boundary.
type mfaInput struct {
	Authorization string `header:"Authorization"`
	AccessToken   string `cookie:"lite-nas-at"`
	Body          struct {
		Action   string `json:"action" enum:"status,start,confirm,disable"`
		Password string `json:"password,omitempty" maxLength:"4096"`
		Code     string `json:"code,omitempty" pattern:"^[0-9]{6}$"`
	}
}

// mfaOutput carries the settings result without caching a provisioning key.
type mfaOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         authcontract.MFAResponse
}
