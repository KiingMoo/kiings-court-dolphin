package main

import (
	"net/http"
	"testing"
)

// A route registered twice makes Go panic at start-up, so the app would never open. This catches it.
func TestRoutesRegisterOnce(t *testing.T) {
	registerOnline(http.NewServeMux())
}
