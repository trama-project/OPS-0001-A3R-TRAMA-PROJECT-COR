// Package loompath centralises the layout of the knowledge folders of a loom.
//
// Every user of a knowledge folder goes through these helpers instead of
// spelling "knowledge/main" by hand, so several knowledge layers can be
// resolved without touching the callers again.
package loompath

import (
	"path"
	"path/filepath"
)

// Root is the folder of a loom that holds every knowledge.
const Root = "knowledge"

// Main is the base knowledge that always applies.
const Main = "main"

// Dir returns the absolute folder of one knowledge of the loom checkout.
func Dir(loom, name string) string {
	return filepath.Join(loom, Root, name)
}

// Rel returns the loom-relative slash path of one knowledge folder.
func Rel(name string) string {
	return path.Join(Root, name)
}

// File returns the absolute path of a file inside one knowledge folder.
func File(loom, name string, elem ...string) string {
	return filepath.Join(append([]string{Dir(loom, name)}, elem...)...)
}

// RelFile returns the loom-relative slash path of a file inside one knowledge.
func RelFile(name string, elem ...string) string {
	return path.Join(append([]string{Rel(name)}, elem...)...)
}
