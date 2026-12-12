// Package fileurl keeps persistent media references independent from their public host.
package fileurl

import (
	"encoding/json"
	"net/url"
	"path"
	"regexp"
	"strings"
)

const ContextKey = "file-url-resolver"

var logicalURLPattern = regexp.MustCompile(`(?i)(?:local|oss|cdn)://[^\s"'<>),]+`)
var htmlURLAttributePattern = regexp.MustCompile(`(?i)\b(?:src|href|poster)\s*=\s*(?:"[^"]*"|'[^']*')`)
var legacyLocalURLPattern = regexp.MustCompile(`(?:^|[\s"'(=])/static/files(?:/[^\s"'<>),]+)?`)

// LogicalURLs returns unresolved persistent file references in HTML or text.
func LogicalURLs(value string) []string {
	return logicalURLPattern.FindAllString(value, -1)
}

// HasLocalReferences reports local URLs that need an absolute host in email.
func HasLocalReferences(value string) bool {
	for _, reference := range LogicalURLs(value) {
		if strings.HasPrefix(strings.ToLower(reference), "local://") {
			return true
		}
	}
	return legacyLocalURLPattern.MatchString(value)
}

// Resolver converts persistent local://, oss:// and cdn:// references to browser URLs.
type Resolver struct {
	LocalPath string
	LocalURL  string
	OSSBucket string
	OSSURL    string
	CDNURL    string
}

func New(localPath, localURL, ossBucket, ossURL, cdnURL string) *Resolver {
	return &Resolver{
		LocalPath: normalizePath(localPath),
		LocalURL:  strings.TrimRight(strings.TrimSpace(localURL), "/"),
		OSSBucket: strings.TrimSpace(ossBucket),
		OSSURL:    strings.TrimRight(strings.TrimSpace(ossURL), "/"),
		CDNURL:    strings.TrimRight(strings.TrimSpace(cdnURL), "/"),
	}
}

func normalizePath(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "/static/files"
	}
	return "/" + strings.Trim(path.Clean("/"+strings.Trim(value, "/")), "/")
}

func cleanKey(value string) string {
	value = strings.TrimSpace(strings.ReplaceAll(value, "\\", "/"))
	return strings.TrimLeft(path.Clean("/"+value), "/")
}

func join(base, key string) string {
	key = cleanKey(key)
	if key == "" || key == "." {
		return base
	}
	parts := strings.Split(key, "/")
	for index, part := range parts {
		decoded, err := url.PathUnescape(part)
		if err != nil {
			decoded = part
		}
		parts[index] = url.PathEscape(decoded)
	}
	return strings.TrimRight(base, "/") + "/" + strings.Join(parts, "/")
}

// LocalURI returns the value stored in the database for a locally managed file.
func LocalURI(key string) string {
	return "local://" + cleanKey(key)
}

// Resolve converts one complete logical or legacy local URL. Unknown values pass through.
func (r *Resolver) Resolve(value string) string {
	original := value
	value = strings.TrimSpace(value)
	switch {
	case strings.HasPrefix(strings.ToLower(value), "local://"):
		return join(r.localBase(), value[len("local://"):])
	case strings.HasPrefix(strings.ToLower(value), "cdn://"):
		if r.CDNURL == "" {
			return original
		}
		return join(r.CDNURL, value[len("cdn://"):])
	case strings.HasPrefix(strings.ToLower(value), "oss://"):
		if r.OSSURL == "" {
			return original
		}
		key := value[len("oss://"):]
		// Older records included the bucket. New records store only the object key.
		if r.OSSBucket != "" {
			key = strings.TrimPrefix(key, r.OSSBucket+"/")
		}
		if key == "" || key == "." {
			return original
		}
		return join(r.OSSURL, key)
	case value == "/static/files" || strings.HasPrefix(value, "/static/files/"):
		return join(r.localBase(), strings.TrimPrefix(value, "/static/files/"))
	case value == r.LocalPath || strings.HasPrefix(value, r.LocalPath+"/"):
		if r.LocalURL == "" {
			return value
		}
		return join(r.LocalURL, strings.TrimPrefix(value, r.LocalPath+"/"))
	default:
		return original
	}
}

func (r *Resolver) localBase() string {
	if r.LocalURL != "" {
		return r.LocalURL
	}
	return r.LocalPath
}

// ResolveText also handles logical references embedded in sanitized HTML fields.
func (r *Resolver) ResolveText(value string) string {
	if resolved := r.Resolve(value); resolved != value {
		return resolved
	}
	value = htmlURLAttributePattern.ReplaceAllStringFunc(value, func(attribute string) string {
		separator := strings.IndexByte(attribute, '=')
		quoted := strings.TrimSpace(attribute[separator+1:])
		if len(quoted) < 2 {
			return attribute
		}
		original := quoted[1 : len(quoted)-1]
		return attribute[:separator+1] + string(quoted[0]) + r.Resolve(original) + string(quoted[0])
	})
	value = logicalURLPattern.ReplaceAllStringFunc(value, r.Resolve)
	return legacyLocalURLPattern.ReplaceAllStringFunc(value, func(match string) string {
		index := strings.Index(match, "/static/files")
		return match[:index] + r.Resolve(match[index:])
	})
}

// ResolveData prepares an API payload without mutating the persistence models.
func (r *Resolver) ResolveData(value any) any {
	encoded, err := json.Marshal(value)
	if err != nil {
		return value
	}
	var decoded any
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		return value
	}
	return r.resolveValue(decoded)
}

func (r *Resolver) resolveValue(value any) any {
	switch current := value.(type) {
	case string:
		return r.ResolveText(current)
	case []any:
		for index := range current {
			current[index] = r.resolveValue(current[index])
		}
	case map[string]any:
		for key := range current {
			current[key] = r.resolveValue(current[key])
		}
	}
	return value
}
