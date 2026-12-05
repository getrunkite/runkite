package state

import (
	"encoding/json"
	"math"
	"reflect"
	"strconv"
	"testing"
)

func TestDecodeRunMetadataPreservesOnlyGenerationFencesExactly(t *testing.T) {
	for _, generation := range []int64{0, 1, 9007199254740993, math.MaxInt64} {
		decimal := strconv.FormatInt(generation, 10)
		raw := []byte(`{"_runkite_attempt_generation":` + decimal + `,"_runkite_completion_generation":` + decimal + `,"ordinary":9007199254740993,"nested":{"_runkite_attempt_generation":1.5},"array":[1,2.5],"text":"unchanged"}`)
		got, err := DecodeRunMetadata(raw)
		if err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{AttemptGenerationKey, CompletionGenerationKey} {
			if actual, ok := got[key].(int64); !ok || actual != generation || MetadataGeneration(got, key) != generation {
				t.Fatalf("exact generation %s was changed: %T %v", decimal, got[key], got[key])
			}
			delete(got, key)
		}
		var original map[string]interface{}
		if err := json.Unmarshal(raw, &original); err != nil {
			t.Fatal(err)
		}
		delete(original, AttemptGenerationKey)
		delete(original, CompletionGenerationKey)
		if !reflect.DeepEqual(got, original) {
			t.Fatalf("ordinary metadata decoding changed: got=%#v want=%#v", got, original)
		}
	}
	for _, value := range []string{"0", "01", "+1", "9007199254740993", "9223372036854775807"} {
		raw, _ := json.Marshal(map[string]interface{}{AttemptGenerationKey: value})
		metadata, err := DecodeRunMetadata(raw)
		if err != nil || metadata[AttemptGenerationKey] != value {
			t.Fatalf("valid legacy integer string changed: value=%q metadata=%#v error=%v", value, metadata, err)
		}
	}
	for _, raw := range [][]byte{nil, []byte("null")} {
		metadata, err := DecodeRunMetadata(raw)
		if err != nil || metadata != nil {
			t.Fatalf("legacy empty metadata changed: %#v %v", metadata, err)
		}
	}
}

func TestDecodeRunMetadataRejectsMalformedGenerationControls(t *testing.T) {
	for _, key := range []string{AttemptGenerationKey, CompletionGenerationKey} {
		for _, value := range []string{`1.5`, `1.0`, `1e0`, `-1`, `9223372036854775808`, `null`, `true`, `{}`, `[]`, `""`, `"no"`, `"1.5"`, `"9223372036854775808"`, `"-1"`} {
			raw := []byte(`{"` + key + `":` + value + `}`)
			if metadata, err := DecodeRunMetadata(raw); err == nil || metadata != nil {
				t.Fatalf("malformed control accepted: key=%s value=%s metadata=%#v error=%v", key, value, metadata, err)
			}
		}
		raw := []byte(`{"` + key + `":1,"` + key + `":2}`)
		if _, err := DecodeRunMetadata(raw); err == nil {
			t.Fatalf("duplicate control %s accepted", key)
		}
	}
}
