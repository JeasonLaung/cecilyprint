package handlers

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"strings"
)

type inboxAttachment struct {
	Index int    `json:"index"`
	Name  string `json:"name"`
	Size  int    `json:"size"`
	Data  []byte `json:"-"`
}

// Archived mail is capped when fetched from IMAP; cap decoded attachments too.
const maxInboxAttachmentBytes = 20 << 20

func archivedAttachments(raw []byte) ([]inboxAttachment, error) {
	message, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	attachments := make([]inboxAttachment, 0)
	if err := collectMailAttachments(message.Header.Get("Content-Type"), message.Header.Get("Content-Transfer-Encoding"), message.Header.Get("Content-Disposition"), message.Header.Get("Content-ID"), message.Body, 0, &attachments); err != nil {
		return nil, err
	}
	return attachments, nil
}

func collectMailAttachments(contentType, transfer, disposition, contentID string, body io.Reader, depth int, result *[]inboxAttachment) error {
	if depth > 8 {
		return nil
	}
	mediaType, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		return nil
	}
	if strings.HasPrefix(mediaType, "multipart/") {
		reader := multipart.NewReader(body, params["boundary"])
		for {
			part, err := reader.NextPart()
			if err == io.EOF {
				return nil
			}
			if err != nil {
				return err
			}
			err = collectMailAttachments(part.Header.Get("Content-Type"), part.Header.Get("Content-Transfer-Encoding"), part.Header.Get("Content-Disposition"), part.Header.Get("Content-ID"), part, depth+1, result)
			part.Close()
			if err != nil {
				return err
			}
		}
	}
	if contentID != "" {
		return nil // CID resources belong to the rendered body.
	}
	dispositionType, dispositionParams, _ := mime.ParseMediaType(disposition)
	name := dispositionParams["filename"]
	if name == "" {
		name = params["name"]
	}
	if dispositionType != "attachment" && name == "" {
		return nil
	}
	if len(*result) >= 20 {
		return fmt.Errorf("too many archived attachments")
	}
	var decoded io.Reader = body
	switch strings.ToLower(strings.TrimSpace(transfer)) {
	case "base64":
		decoded = base64.NewDecoder(base64.StdEncoding, mimeBase64Reader{body})
	case "quoted-printable":
		decoded = quotedprintable.NewReader(body)
	}
	data, err := io.ReadAll(io.LimitReader(decoded, maxInboxAttachmentBytes+1))
	if err != nil || len(data) > maxInboxAttachmentBytes {
		return fmt.Errorf("archived attachment exceeds size limit or is invalid")
	}
	name = safeAttachmentName(name)
	*result = append(*result, inboxAttachment{Index: len(*result), Name: name, Size: len(data), Data: data})
	return nil
}

// Some archived messages fold base64 lines with leading spaces. MIME whitespace
// is not part of the encoded payload, but Go's base64 decoder only skips CR/LF.
type mimeBase64Reader struct{ io.Reader }

func (reader mimeBase64Reader) Read(buffer []byte) (int, error) {
	for {
		read, err := reader.Reader.Read(buffer)
		kept := 0
		for _, char := range buffer[:read] {
			if char != ' ' && char != '\t' && char != '\r' && char != '\n' {
				buffer[kept] = char
				kept++
			}
		}
		if kept > 0 || err != nil {
			return kept, err
		}
	}
}

func safeAttachmentName(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	if index := strings.LastIndexByte(name, '/'); index >= 0 {
		name = name[index+1:]
	}
	name = strings.Map(func(char rune) rune {
		if char < 32 || char == 127 {
			return -1
		}
		return char
	}, name)
	if name == "" || name == "." || name == ".." {
		return "attachment"
	}
	return name
}
