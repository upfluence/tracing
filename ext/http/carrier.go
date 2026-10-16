package http

import (
	"net/http"
	"strings"
)

// HeaderCarrier is a propagation.Carrier backed by HTTP headers. When a
// header appears several times, Get returns the values joined with a comma,
// as HTTP permits.
type HeaderCarrier http.Header

func (hc HeaderCarrier) Get(k string) string {
	return strings.Join(http.Header(hc).Values(k), ",")
}

func (hc HeaderCarrier) Set(k string, v string) { http.Header(hc).Set(k, v) }
