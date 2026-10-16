// Package record defines the data types shared by tracers, propagators and
// collectors: trace and span identifiers, span contexts, attributes and the
// immutable representation of a finished span handed to collectors.
//
// The data model follows the W3C Trace Context specification and the
// OpenTelemetry tracing semantics so that exporting to OpenTelemetry
// compatible backends only requires a thin mapping.
//
// This package has no dependency outside of the standard library so that
// external collector implementations can depend on it cheaply.
package record
