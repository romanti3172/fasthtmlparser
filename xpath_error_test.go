package fasthtmlparser

import (
	"strings"
	"testing"
)

func TestXPathCutShortSaysUnexpectedEnd(t *testing.T) {
	_, err := CompileXPath("//a[")
	if err == nil || !strings.Contains(err.Error(), "unexpected end of the expression") {
		t.Errorf("got %v", err)
	}
}
