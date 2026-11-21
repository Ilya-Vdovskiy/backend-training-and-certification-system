package main

import (
	"net/url"
	"strings"
)

func validProductionOrigins(raw string) bool {
	if raw == "" {
		return false
	}
	for _, value := range strings.Split(raw, ",") {
		u, err := url.Parse(strings.TrimSpace(value))
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
			return false
		}
	}
	return true
}
