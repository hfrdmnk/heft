// Package engine reads workout lines and decides progression. The server imports it, and TinyGo compiles it to
// WebAssembly for the web app, so it avoids encoding/json, fmt and regexp.
package engine
