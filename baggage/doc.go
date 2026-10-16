// Package baggage implements the W3C Baggage specification: application
// defined key value pairs that travel with a request across process
// boundaries, next to the trace context.
//
// Unlike the trace state, which is reserved to tracing vendors, baggage is
// meant to be read and written by applications.
package baggage
