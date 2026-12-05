// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package media

import (
	"encoding/json/jsontext"
	"testing"
)

func TestExtractImageInputValue(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{name: "bare string", raw: `"data:image/png;base64,AAA"`, want: "data:image/png;base64,AAA"},
		{name: "image_url object", raw: `{"image_url":{"url":"data:image/jpeg;base64,BBB"}}`, want: "data:image/jpeg;base64,BBB"},
		{name: "url field", raw: `{"url":"data:image/png;base64,CCC"}`, want: "data:image/png;base64,CCC"},
		{name: "data field", raw: `{"data":"DDDD"}`, want: "DDDD"},
		{name: "b64_json field", raw: `{"b64_json":"EEEE"}`, want: "EEEE"},
		{name: "image_url wins over url", raw: `{"image_url":{"url":"FIRST"},"url":"SECOND"}`, want: "FIRST"},
		{name: "empty string", raw: `""`, want: ""},
		{name: "null", raw: `null`, want: ""},
		{name: "number is not an image", raw: `42`, want: ""},
		{name: "empty object", raw: `{}`, want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := extractImageInputValue(jsontext.Value(tt.raw)); got != tt.want {
				t.Errorf("extractImageInputValue(%s) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}

func TestCollectImageInputs(t *testing.T) {
	raw := func(s string) jsontext.Value { return jsontext.Value(s) }
	got := collectImageInputs(
		[]jsontext.Value{raw(`"ref1"`), raw(`{"image_url":{"url":"ref2"}}`)},
		[]jsontext.Value{raw(`"img1"`)},
		raw(`"ref-single"`),
		raw(`"img-single"`),
	)
	want := []string{"ref1", "ref2", "img1", "ref-single", "img-single"}
	if len(got) != len(want) {
		t.Fatalf("collectImageInputs() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("collectImageInputs()[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestCollectImageInputsCapsAtTen(t *testing.T) {
	refs := make([]jsontext.Value, 12)
	for i := range refs {
		refs[i] = jsontext.Value(`"x"`)
	}
	if got := collectImageInputs(refs, nil, nil, nil); len(got) != MaxReferenceImages {
		t.Errorf("collectImageInputs() returned %d images, want %d", len(got), MaxReferenceImages)
	}
}
