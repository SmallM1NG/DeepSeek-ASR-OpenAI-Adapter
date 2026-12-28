// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"os"

	"deepseek-asr-openai-adapter/internal/app"
)

func main() {
	os.Exit(app.Run(os.Args[1:]))
}
