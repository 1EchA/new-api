package relay

import (
	"encoding/json"
	"io"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/gin-gonic/gin"
)

func TestClaudePassThroughParamOverridePreservesUnknownFields(t *testing.T) {
	rule := map[string]interface{}{
		"operations": []interface{}{
			map[string]interface{}{
				"path": "temperature",
				"mode": "delete",
				"conditions": []interface{}{
					map[string]interface{}{"path": "model", "mode": "full", "value": "claude-sonnet-5"},
					map[string]interface{}{"path": "model", "mode": "full", "value": "claude-opus-4-8"},
				},
			},
		},
	}

	tests := []struct {
		name            string
		model           string
		withOverride    bool
		wantTemperature bool
	}{
		{name: "matching model", model: "claude-sonnet-5", withOverride: true, wantTemperature: false},
		{name: "second matching model", model: "claude-opus-4-8", withOverride: true, wantTemperature: false},
		{name: "unrelated model", model: "claude-sonnet-4", withOverride: true, wantTemperature: true},
		{name: "no override", model: "claude-sonnet-5", withOverride: false, wantTemperature: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := []byte(`{"model":"` + tt.model + `","temperature":0.7,"vendor_extension":{"trace":true},"messages":[{"role":"user","content":"hello"}]}`)
			storage, err := common.CreateBodyStorage(body)
			if err != nil {
				t.Fatalf("CreateBodyStorage returned error: %v", err)
			}
			defer storage.Close()

			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Set(common.KeyBodyStorage, storage)
			info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{}}
			if tt.withOverride {
				info.ParamOverride = rule
				info.ChannelMeta.ParamOverride = rule
			}

			requestBody, closeBody, newAPIError := claudePassThroughRequestBody(c, info)
			if newAPIError != nil {
				t.Fatalf("claudePassThroughRequestBody returned error: %v", newAPIError)
			}
			if closeBody != nil {
				defer closeBody.Close()
			}
			got, err := io.ReadAll(requestBody)
			if err != nil {
				t.Fatalf("reading request body returned error: %v", err)
			}

			var decoded map[string]interface{}
			if err := json.Unmarshal(got, &decoded); err != nil {
				t.Fatalf("result is not valid JSON: %v", err)
			}
			_, hasTemperature := decoded["temperature"]
			if hasTemperature != tt.wantTemperature {
				t.Fatalf("temperature presence = %v, want %v; body=%s", hasTemperature, tt.wantTemperature, got)
			}
			extension, ok := decoded["vendor_extension"].(map[string]interface{})
			if !ok || extension["trace"] != true {
				t.Fatalf("unknown vendor extension was not preserved: %s", got)
			}
		})
	}
}
