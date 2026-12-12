package oauth

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestVKFragmentRequiresSingleBearerAndExpiry(t *testing.T) {
	const good = "state=fixture&access_token=local%2Bonly%3D&expire_time=2000&token_type=bearer"
	cb, ok := ParseVKFragment(good, 1000)
	if !ok || cb.State != "fixture" || cb.AccessToken != "local+only=" || cb.ExpiresAt != 2000 || cb.Code != "" {
		t.Fatal("invalid fragment")
	}
	if raw, err := json.Marshal(cb); err != nil || strings.Contains(string(raw), "local") || strings.Contains(string(raw), "2000") {
		t.Fatal("serialized callback secret")
	}
	deny, ok := ParseVKFragment("state=fixture&error=access_denied&error_description=no", 1000)
	if !ok || deny.State != "fixture" || deny.AccessToken != "" {
		t.Fatal("denial not recognized")
	}
	for _, raw := range []string{good + "&error=no", good + "&error_description=no", good + "&code=no", good + "&state=b", good + "&token_type=bearer", good + "&access_token=other", good + "&expire_time=5000", good + "&refresh_token=bad", strings.Replace(good, "2000", "1000", 1), strings.Replace(good, "2000", "2000000000000", 1), strings.Replace(good, "bearer", "Basic", 1), strings.Replace(good, "local", "%0D%0A", 1), strings.Replace(good, "local", strings.Repeat("a", 8192), 1), "state=fixture&error=x&expire_time=1234", "error=denied", "state=fixture&error="} {
		if _, ok := ParseVKFragment(raw, 1000); ok {
			t.Fatal("accepted ambiguous, mixed or expired callback")
		}
	}
	r := NewCallbackReceiver()
	if err := r.Browser(func(string) error { return nil })("https://auth.invalid/?state=fixture"); err != nil {
		t.Fatal(err)
	}
	wrong := cb
	wrong.State = "another"
	if r.Accept(wrong) || !r.Accept(cb) || r.Accept(cb) || <-r.Replies() != cb {
		t.Fatal("incorrect callback acceptance")
	}
}
