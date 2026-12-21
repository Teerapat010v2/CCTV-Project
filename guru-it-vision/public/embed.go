// Package public holds the web UI, compiled into the server binary.
package public

import "embed"

//go:embed index.html app.js app.css i18n.js icon.png icon.ico js
var FS embed.FS
