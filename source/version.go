package main

import (
	_ "embed"
	"strings"
)

//go:embed VERSION
var embeddedVersion string

var appVersion = strings.TrimSpace(embeddedVersion)
