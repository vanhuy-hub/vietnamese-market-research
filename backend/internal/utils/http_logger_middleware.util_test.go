package utils

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestHttpResponseLoggerOmitBodyStillWritesResponse(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	logger := NewHttpResponseLogger(ctx.Writer)
	logger.Header().Set("Content-Type", "application/json")
	logger.OmitBody()

	payload := []byte(`{"data":{"type":"FeatureCollection"}}`)
	if _, err := logger.Write(payload); err != nil {
		t.Fatal(err)
	}

	if recorder.Body.String() != string(payload) {
		t.Fatalf("client body = %q", recorder.Body.String())
	}
	responseData := logger.ResponseData()
	if responseData["body_omitted"] != true {
		t.Fatalf("response data = %+v", responseData)
	}
	if _, exists := responseData["body"]; exists {
		t.Fatalf("omitted response unexpectedly retained body: %+v", responseData)
	}
}
