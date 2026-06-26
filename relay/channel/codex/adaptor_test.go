package codex

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"

	"github.com/gin-gonic/gin"
)

func TestGetRequestURLForImageGeneration(t *testing.T) {
	adaptor := &Adaptor{}
	info := &relaycommon.RelayInfo{
		ChannelBaseUrl: "https://chatgpt.com",
		ChannelType:    constant.ChannelTypeCodex,
		RelayMode:      relayconstant.RelayModeImagesGenerations,
	}

	got, err := adaptor.GetRequestURL(info)
	if err != nil {
		t.Fatalf("GetRequestURL returned error: %v", err)
	}
	const want = "https://chatgpt.com/backend-api/codex/images/generations"
	if got != want {
		t.Fatalf("GetRequestURL() = %q, want %q", got, want)
	}
}

func TestConvertImageRequestPassesThroughTopLevelFields(t *testing.T) {
	adaptor := &Adaptor{}
	info := &relaycommon.RelayInfo{RelayMode: relayconstant.RelayModeImagesGenerations}
	request := dto.ImageRequest{
		Model:      "gpt-image-2",
		Prompt:     "4K validation poster",
		Size:       "3840x2160",
		Quality:    "high",
		Background: []byte(`"auto"`),
	}

	got, err := adaptor.ConvertImageRequest(gin.CreateTestContextOnly(httptest.NewRecorder(), gin.New()), info, request)
	if err != nil {
		t.Fatalf("ConvertImageRequest returned error: %v", err)
	}
	converted, ok := got.(dto.ImageRequest)
	if !ok {
		t.Fatalf("ConvertImageRequest returned %T, want dto.ImageRequest", got)
	}
	if converted.Model != request.Model || converted.Prompt != request.Prompt || converted.Size != request.Size || converted.Quality != request.Quality {
		t.Fatalf("ConvertImageRequest did not preserve request fields: %#v", converted)
	}
}

func TestSetupRequestHeaderForImageGeneration(t *testing.T) {
	adaptor := &Adaptor{}
	info := &relaycommon.RelayInfo{
		ApiKey:    `{"access_token":"test-access-token","account_id":"test-account-id"}`,
		RelayMode: relayconstant.RelayModeImagesGenerations,
	}
	header := http.Header{}

	if err := adaptor.SetupRequestHeader(gin.CreateTestContextOnly(httptest.NewRecorder(), gin.New()), &header, info); err != nil {
		t.Fatalf("SetupRequestHeader returned error: %v", err)
	}
	if got := header.Get("Authorization"); got != "Bearer test-access-token" {
		t.Fatalf("Authorization = %q", got)
	}
	if got := header.Get("chatgpt-account-id"); got != "test-account-id" {
		t.Fatalf("chatgpt-account-id = %q", got)
	}
	if got := header.Get("OpenAI-Beta"); got != "" {
		t.Fatalf("OpenAI-Beta = %q, want empty for images endpoint", got)
	}
	if got := header.Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q", got)
	}
	if got := header.Get("Accept"); !strings.Contains(got, "application/json") {
		t.Fatalf("Accept = %q, want application/json", got)
	}
}
