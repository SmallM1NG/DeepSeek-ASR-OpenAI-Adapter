// Package i18n provides the adapter's built-in messages. A language belongs to
// a configuration, not the process or an audio transcription request.
package i18n

import "fmt"

type Language string

const (
	English  Language = "en-US"
	Chinese  Language = "zh-CN"
	Japanese Language = "ja-JP"
	Korean   Language = "ko-KR"
	Russian  Language = "ru-RU"
)

func (lang Language) Validate() error {
	switch lang {
	case English, Chinese, Japanese, Korean, Russian:
		return nil
	}
	return fmt.Errorf("language must be one of: %s, %s, %s, %s, %s", English, Chinese, Japanese, Korean, Russian)
}

// Message IDs are internal to this build. The catalog is populated only by
// package initializers, then read concurrently. Zero means no message.
type Message int

var catalog = [][5]string{{}}

func message(en, zh, ja, ko, ru string) Message {
	catalog = append(catalog, [5]string{en, zh, ja, ko, ru})
	return Message(len(catalog) - 1)
}

func (lang Language) Text(id Message) string {
	row := &catalog[id]
	switch lang {
	case Chinese:
		return row[1]
	case Japanese:
		return row[2]
	case Korean:
		return row[3]
	case Russian:
		return row[4]
	default:
		return row[0]
	}
}

func (lang Language) Format(id Message, args ...any) string {
	return fmt.Sprintf(lang.Text(id), args...)
}
