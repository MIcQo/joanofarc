// Package cpuclock measures the core clock on architectures without a
// user-readable cycle counter. It is separate from package platform because
// Go assembly cannot live in a package that uses cgo.
package cpuclock
