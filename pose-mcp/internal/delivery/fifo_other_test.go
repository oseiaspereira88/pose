//go:build !unix

package delivery_test

import "testing"

func assertFIFODoesNotBlock(*testing.T, string, func()) {}
