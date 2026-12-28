package app

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"deepseek-asr-openai-adapter/internal/config"
	"deepseek-asr-openai-adapter/internal/deepseek"
	"deepseek-asr-openai-adapter/internal/eventlog"
	"deepseek-asr-openai-adapter/internal/i18n"
	"golang.org/x/term"
)

const keyCheckTimeout = 8 * time.Second

// Avoid putting secrets in the command line, shell history or terminal output.
func readKey(lang i18n.Language) (string, error) {
	fd := int(os.Stdin.Fd())
	var key string
	if term.IsTerminal(fd) {
		fmt.Fprint(os.Stderr, lang.Text(i18n.KeyPrompt))
		value, err := term.ReadPassword(fd)
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return "", errors.New(lang.Text(i18n.KeyCancelled))
		}
		key = string(value)
	} else {
		scanner := bufio.NewScanner(io.LimitReader(os.Stdin, 4098))
		if scanner.Scan() {
			key = scanner.Text()
		}
	}
	if !config.ValidKey(key) {
		return "", errors.New(lang.Text(i18n.KeyInvalid))
	}
	return key, nil
}

func verifyKey(ctx context.Context, key string, lang i18n.Language) error {
	err := deepseek.New(keyCheckTimeout).CheckKey(ctx, key)
	if err == nil {
		eventlog.Log(eventlog.OK, "AUTH", lang.Text(i18n.LogKey), lang.Text(i18n.KeyOK))
		return nil
	}
	var upstream *deepseek.Error
	if errors.As(err, &upstream) {
		switch upstream.Status {
		case 401, 403:
			return errors.New(lang.Text(i18n.KeyDenied))
		case 402:
			return errors.New(lang.Text(i18n.KeyNoBalance))
		case 429:
			return errors.New(lang.Text(i18n.KeyLimited))
		case 408, 504:
			return errors.New(lang.Text(i18n.KeyTimeout))
		}
	}
	return errors.New(lang.Text(i18n.KeyUnknown))
}
