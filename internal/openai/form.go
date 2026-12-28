package openai

import (
	"errors"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"os"
	"strings"

	"deepseek-asr-openai-adapter/internal/i18n"
)

const maxFieldSize = 64 << 10

// Use fixed display labels from magic bytes, not untrusted metadata. The
// actual format validation still belongs to the audio decoder.
func mediaLabel(file io.ReaderAt, lang i18n.Language) string {
	var header [12]byte
	if _, err := file.ReadAt(header[:], 0); err == nil {
		switch {
		case string(header[:4]) == "RIFF" && string(header[8:]) == "WAVE":
			return "WAV"
		case string(header[:4]) == "OggS":
			return "Ogg"
		case string(header[:4]) == "fLaC":
			return "FLAC"
		case string(header[4:8]) == "ftyp":
			return "MP4/M4A"
		case string(header[:4]) == "\x1a\x45\xdf\xa3":
			return "WebM/Matroska"
		case string(header[:3]) == "ID3" || (header[0] == 0xff && header[1]&0xe6 == 0xe2):
			return "MP3"
		}
	}
	return lang.Text(i18n.HTTPOtherFormat)
}

func readForm(reader *multipart.Reader, file *os.File, maxBytes int64) (string, *apiError) {
	fields := make(map[string]string)
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", uploadError(err)
		}
		name := part.FormName()
		if name == "" || len(name) > 128 || len(fields) >= 32 {
			return "", invalid(400, "invalid_multipart", i18n.HTTPInvalidFields, "")
		}
		if _, exists := fields[name]; exists {
			return "", invalid(400, "duplicate_parameter", i18n.HTTPDuplicateField, name)
		}
		if name == "file" {
			n, err := io.Copy(file, io.LimitReader(part, maxBytes+1))
			if err != nil {
				return "", uploadError(err)
			}
			if n > maxBytes {
				return "", fileTooLarge()
			}
			if n == 0 {
				return "", invalid(400, "invalid_audio", i18n.HTTPEmptyFile, name)
			}
			fields[name] = "present"
			continue
		}
		if part.FileName() != "" {
			return "", invalid(400, "invalid_file_field", i18n.HTTPInvalidFileField, name)
		}
		value, err := io.ReadAll(io.LimitReader(part, maxFieldSize+1))
		if err != nil {
			return "", uploadError(err)
		}
		if len(value) > maxFieldSize {
			return "", invalid(400, "parameter_too_large", i18n.HTTPFieldTooLarge, name)
		}
		switch name {
		case "model", "response_format", "stream":
		case "language", "prompt", "temperature": // Accepted for compatibility, not sent upstream.
		default:
			return "", invalid(400, "unsupported_parameter", i18n.HTTPUnsupportedParameter, name)
		}
		fields[name] = strings.TrimSpace(string(value))
	}
	for _, name := range []string{"file", "model"} {
		if fields[name] == "" {
			return "", invalid(400, "missing_required_parameter", i18n.HTTPMissingField, name, name)
		}
	}
	if fields["model"] != modelID {
		return "", invalid(404, "model_not_found", i18n.HTTPModelNotFound, "model", modelID)
	}
	if stream := fields["stream"]; stream != "" && stream != "0" && !strings.EqualFold(stream, "false") {
		return "", invalid(400, "unsupported_value", i18n.HTTPStreamingUnsupported, "stream")
	}
	format := fields["response_format"]
	if format != "" && format != "json" && format != "text" {
		return "", invalid(400, "unsupported_value", i18n.HTTPUnsupportedFormat, "response_format")
	}
	return format, nil
}

func uploadError(err error) *apiError {
	var tooLarge *http.MaxBytesError
	var diskError *os.PathError
	var networkError net.Error
	switch {
	case errors.As(err, &tooLarge):
		return fileTooLarge()
	case errors.As(err, &diskError):
		return internalError()
	case errors.As(err, &networkError) && networkError.Timeout():
		return invalid(http.StatusRequestTimeout, "upload_timeout", i18n.HTTPUploadTimeout, "")
	default:
		return invalid(400, "invalid_multipart", i18n.HTTPMultipartReadFailed, "")
	}
}
