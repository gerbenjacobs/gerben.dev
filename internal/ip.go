package internal

import "net/http"

func GetIP(r *http.Request) string {
	// get real IP from CF-Connecting-IP
	ip := r.Header.Get("CF-Connecting-IP")
	if ip == "" {
		// fallback to remote address
		ip = r.RemoteAddr
	}
	return ip
}
