package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/http"
)

// A second launch can reopen the existing host window. The listener proves it
// owns the on-disk session before the launcher gives the browser its host link.
func instanceProof(secret []byte, challenge string) string {
	m := hmac.New(sha256.New, secret)
	m.Write([]byte("stabbur-instance-v1/" + challenge))
	return hex.EncodeToString(m.Sum(nil))
}

func withIdentity(d *desktop) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/.well-known/stabbur-instance" {
			d.ServeHTTP(w, r)
			return
		}
		h, p, _ := net.SplitHostPort(r.Host)
		challenge := r.URL.Query().Get("nonce")
		decoded, err := hex.DecodeString(challenge)
		if r.Method != "GET" || !localPeer(r.RemoteAddr).IsLoopback() || h != "127.0.0.1" || p == "" || err != nil || len(decoded) != 32 {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte(instanceProof([]byte(d.token), challenge)))
	})
}

func currentInstance(c *http.Client, r *http.Request, secret []byte) bool {
	nonce, err := secureToken(32)
	if err != nil {
		return false
	}
	challenge := hex.EncodeToString([]byte(nonce)[:32])
	r.URL.Path = "/.well-known/stabbur-instance"
	q := r.URL.Query()
	q.Set("nonce", challenge)
	r.URL.RawQuery = q.Encode()
	resp, err := c.Do(r)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == 200 && equal(limitedBody(resp.Body), instanceProof(secret, challenge))
}
