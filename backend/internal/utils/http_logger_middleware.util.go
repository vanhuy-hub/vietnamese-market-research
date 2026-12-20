package utils

import (
	"bytes"
	"encoding/json"
	"io"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
)

const maxLoggedBodyBytes int64 = 64 * 1024 //64KB

type HttpResponseLogger struct {
	gin.ResponseWriter //Writer thật , gửi cho client
	//Không lưu hết response vì có thể quá lớn
	body      bytes.Buffer //buffer phụ, chỉ lưu response preview để ghi log
	truncated bool         //cho biêt repview có bị cắt hay không
	omitBody  bool         //response lớn như GeoJSON chỉ ghi kích thước, không ghi nội dung
}

func NewHttpResponseLogger(writer gin.ResponseWriter) *HttpResponseLogger {
	return &HttpResponseLogger{
		ResponseWriter: writer,
	}
}

func (w *HttpResponseLogger) Body() bytes.Buffer {
	return w.body
}

func (w *HttpResponseLogger) Truncated() bool {
	return w.truncated
}

func (w *HttpResponseLogger) OmitBody() {
	w.omitBody = true
	w.body.Reset()
}

func (w *HttpResponseLogger) Write(data []byte) (int, error) {
	if w.omitBody {
		return w.ResponseWriter.Write(data)
	}
	remaining := int(maxLoggedBodyBytes) - w.body.Len()
	if remaining > 0 {
		if len(data) > remaining {
			_, _ = w.body.Write(data[:remaining])
			w.truncated = true
		} else {
			_, _ = w.body.Write(data)
		}
	} else if len(data) > 0 {
		w.truncated = true
	}

	return w.ResponseWriter.Write(data)
}

func (w *HttpResponseLogger) ResponseData() map[string]any {
	responseData := map[string]any{
		"content_type": w.ResponseWriter.Header().Get("Content-Type"),
		"body_size":    w.ResponseWriter.Size(),
	}
	if w.omitBody {
		responseData["body_omitted"] = true
	} else if isLoggableBody(responseData["content_type"].(string)) {
		responseData["body"] = bodyPreview(w.body.Bytes())
		responseData["body_truncated"] = w.truncated
	}
	return responseData
}

func GetRequestData(ctx *gin.Context) map[string]any {
	contentType := ctx.GetHeader("Content-Type")
	normalizedContentType := strings.ToLower(contentType)
	data := map[string]any{
		"content_type":   contentType,
		"content_length": ctx.Request.ContentLength,
	}

	if ctx.Request.URL.Path == "/api/v1/assistant/guest/messages" {
		data["body_omitted"] = true
		return data
	}
	if ctx.Request.Body == nil || ctx.Request.ContentLength == 0 {
		return data
	}
	if strings.HasPrefix(normalizedContentType, "multipart/form-data") {
		return multipartRequestData(ctx, data)
	}
	if ctx.Request.ContentLength < 0 || ctx.Request.ContentLength > maxLoggedBodyBytes {
		data["body_omitted"] = true
		return data
	}
	if !isLoggableBody(contentType) {
		data["body_omitted"] = true
		return data
	}

	body, err := io.ReadAll(ctx.Request.Body)
	ctx.Request.Body = io.NopCloser(bytes.NewReader(body))
	if err != nil {
		data["body_read_error"] = err.Error()
		return data
	}

	if strings.HasPrefix(normalizedContentType, "application/json") {
		var parsed any
		if err := json.Unmarshal(body, &parsed); err == nil {
			data["body"] = redactSensitiveFields(parsed)
			return data
		}
	}
	if strings.HasPrefix(normalizedContentType, "application/x-www-form-urlencoded") {
		if values, err := url.ParseQuery(string(body)); err == nil {
			data["body"] = redactFormValues(values)
			return data
		}
	}

	data["body"] = bodyPreview(body)
	return data
}

// multipart can have both files and fields(json)
func multipartRequestData(ctx *gin.Context, data map[string]any) map[string]any {
	if err := ctx.Request.ParseMultipartForm(maxLoggedBodyBytes); err != nil {
		data["multipart_read_error"] = err.Error()
		return data
	}

	form := ctx.Request.MultipartForm
	if form == nil {
		return data
	}
	//fiels (json)
	data["fields"] = redactMultipartValues(form.Value)

	//files
	files := make([]map[string]any, 0)
	for fieldName, headers := range form.File {
		for _, header := range headers {
			files = append(files, map[string]any{
				"field_name":   fieldName,
				"file_name":    header.Filename,
				"size_bytes":   header.Size,
				"content_type": header.Header.Get("Content-Type"),
			})
		}
	}
	data["files"] = files
	return data
}

func isLoggableBody(contentType string) bool {
	contentType = strings.ToLower(contentType)
	return strings.HasPrefix(contentType, "application/json") ||
		strings.HasPrefix(contentType, "application/x-www-form-urlencoded") ||
		strings.HasPrefix(contentType, "text/")
}

func bodyPreview(body []byte) string {
	if len(body) <= int(maxLoggedBodyBytes) {
		return string(body)
	}
	return string(body[:maxLoggedBodyBytes])
}

// redact params value
func redactFormValues(values url.Values) map[string]any {
	result := make(map[string]any, len(values))
	for key, value := range values {
		if isSensitiveField(key) {
			result[key] = "[REDACTED]"
		} else {
			result[key] = value
		}
	}
	return result
}

// Redact fields of multipart-form (application/json)
func redactMultipartValues(values url.Values) map[string]any {
	result := make(map[string]any, len(values))
	for key, value := range values {
		if isSensitiveField(key) {
			result[key] = "[REDACTED]"
			continue
		}

		parsedValues := make([]any, 0, len(value))
		for _, item := range value {
			parsedValues = append(parsedValues, parseAndRedactJSON(item))
		}
		if len(parsedValues) == 1 {
			result[key] = parsedValues[0] //=>single 1-1
		} else {
			result[key] = parsedValues //slice[]
		}
	}
	return result
}

func parseAndRedactJSON(value string) any {
	var parsed any
	if json.Unmarshal([]byte(value), &parsed) == nil {
		return redactSensitiveFields(parsed)
	}
	return value
}

// Normalize field value - map[string]any, slice[](element may be a map[...] => execute recursively ) (sensitive field)
func redactSensitiveFields(value any) any {
	switch current := value.(type) {
	case map[string]any:
		for key, nested := range current {
			if isSensitiveField(key) {
				current[key] = "[REDACTED]"
			} else {
				current[key] = redactSensitiveFields(nested)
			}
		}
	case []any:
		for index, nested := range current {
			current[index] = redactSensitiveFields(nested)
		}
	}
	return value
}

// Check sensitive field name
func isSensitiveField(key string) bool {
	key = strings.ToLower(key)

	return strings.Contains(key, "password") ||
		strings.Contains(key, "secret") ||
		strings.Contains(key, "token") ||
		strings.Contains(key, "authorization") ||
		strings.Contains(key, "api_key") ||
		key == "otp" ||
		strings.Contains(key, "otp_hash") ||
		strings.Contains(key, "otp_mac")
}
