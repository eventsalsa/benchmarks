package subscribers

import (
	"testing"

	"github.com/ThreeDotsLabs/watermill/message"

	"github.com/example/library-loans/services/backend/internal/shared/infra/msgkit"
)

func TestParseSourceVersionFailClosed(t *testing.T) {
	msgWith := func(val string, present bool) *message.Message {
		m := message.NewMessage("id-1", nil)
		if present {
			m.Metadata.Set(msgkit.SourceVersionHeader, val)
		}
		return m
	}

	if v, err := parseSourceVersion(msgWith("", false)); err != nil || v != 0 {
		t.Fatalf("absent header: got (%d, %v), want (0, nil)", v, err)
	}
	if v, err := parseSourceVersion(msgWith("42", true)); err != nil || v != 42 {
		t.Fatalf("valid positive header: got (%d, %v), want (42, nil)", v, err)
	}
	for _, bad := range []string{"abc", "1.5", "0", "-3", "   "} {
		v, err := parseSourceVersion(msgWith(bad, true))
		if err == nil || !msgkit.IsPermanent(err) || v != 0 {
			t.Fatalf("bad header %q: got (%d, %v), want (0, permanent error)", bad, v, err)
		}
	}
}
