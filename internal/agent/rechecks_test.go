package agent

import (
	"fmt"
	"testing"

	dk "github.com/sanm00/dayKnow"
)

func TestReviewCacheIsBoundedAndIsolated(t *testing.T) {
	var first, second reviewCache
	for i := range 257 {
		first.remember(dk.ReferenceCandidate{ReviewID: fmt.Sprintf("%032x", i), Space: "test"})
	}
	if _, ok := first.lookup(fmt.Sprintf("%032x", 0)); ok {
		t.Fatal("old handle retained")
	}
	id := fmt.Sprintf("%032x", 256)
	first.submitted(id, dk.Note{ID: "variant", Revision: "revision"})
	if ref, ok := first.lookup(id); !ok || ref.SubmittedID != "variant" || ref.SubmittedRevision != "revision" || ref.space != "test" {
		t.Fatal(ref)
	}
	if _, ok := second.lookup(id); ok {
		t.Fatal("cross-session review")
	}
}
