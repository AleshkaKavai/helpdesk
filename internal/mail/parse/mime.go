package parse

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"strings"
)

// Attachment представляет одно вложение (например, изображение).
type Attachment struct {
	Filename    string // имя файла из Content-Disposition или Content-Type
	ContentType string // MIME-тип
	ContentID   string // Content-ID (без угловых скобок)
	Data        []byte // исходные байты вложения
}

// ParsedEmail содержит результат разбора письма.
type ParsedEmail struct {
	TextBody    string       // text/plain
	HTMLBody    string       // text/html
	Attachments []Attachment // все вложения (image/png, ...)
}

// ParseEmail разбирает сырую строку MIME-сообщения.
// Ожидается, что строка начинается с границы (--boundary).
func ParseEmail(raw string) (*ParsedEmail, error) {
	// Определяем основную границу по первой строке
	scanner := bufio.NewScanner(strings.NewReader(raw))
	if !scanner.Scan() {
		return nil, errors.New("пустая строка")
	}
	firstLine := scanner.Text()
	if !strings.HasPrefix(firstLine, "--") || strings.HasSuffix(firstLine, "--") {
		return nil, fmt.Errorf("некорректная первая строка границы: %s", firstLine)
	}
	boundary := firstLine[2:]
	boundary = strings.TrimSuffix(boundary, "\r") // CRLF

	// Создаём multipart-читатель с найденной границей
	mpReader := multipart.NewReader(strings.NewReader(raw), boundary)
	return parseMultipart(mpReader)
}

// parseMultipart рекурсивно разбирает части multipart-контейнера.
func parseMultipart(r *multipart.Reader) (*ParsedEmail, error) {
	result := &ParsedEmail{}

	for {
		part, err := r.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("ошибка чтения части: %w", err)
		}

		contentType := part.Header.Get("Content-Type")
		mediaType, params, _ := mime.ParseMediaType(contentType)

		switch {
		case strings.HasPrefix(mediaType, "multipart/"):
			// Вложенный multipart (alternative, related, mixed…)
			subBoundary := params["boundary"]
			if subBoundary == "" {
				return nil, fmt.Errorf("multipart-часть не содержит boundary")
			}
			subReader := multipart.NewReader(part, subBoundary)
			subParsed, err := parseMultipart(subReader)
			if err != nil {
				return nil, err
			}
			// Собираем результаты из вложенного контейнера
			if subParsed.TextBody != "" && result.TextBody == "" {
				result.TextBody = subParsed.TextBody
			}
			if subParsed.HTMLBody != "" && result.HTMLBody == "" {
				result.HTMLBody = subParsed.HTMLBody
			}
			result.Attachments = append(result.Attachments, subParsed.Attachments...)

		case mediaType == "text/plain":
			data, err := io.ReadAll(part)
			if err != nil {
				return nil, err
			}
			result.TextBody = string(data)

		case mediaType == "text/html":
			data, err := io.ReadAll(part)
			if err != nil {
				return nil, err
			}
			result.HTMLBody = string(data)

		default:
			// Всё остальное (изображения, application/octet-stream и т.п.) считаем вложением
			data, err := io.ReadAll(part)
			if err != nil {
				return nil, err
			}

			filename := part.FileName()
			if filename == "" {
				if name, ok := params["name"]; ok {
					filename = name
				}
			}
			contentID := strings.Trim(part.Header.Get("Content-ID"), "<>")

			result.Attachments = append(result.Attachments, Attachment{
				Filename:    filename,
				ContentType: mediaType,
				ContentID:   contentID,
				Data:        data,
			})
		}
	}
	return result, nil
}
