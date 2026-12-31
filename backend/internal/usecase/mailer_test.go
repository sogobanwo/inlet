package usecase

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type fakeOutbox struct {
	due  []QueuedEmail
	done map[string]string
}

func (f *fakeOutbox) ClaimEmails(context.Context) ([]QueuedEmail, error) { return f.due, nil }
func (f *fakeOutbox) EmailSent(_ context.Context, id string) error       { f.done[id] = "sent"; return nil }
func (f *fakeOutbox) EmailFailed(_ context.Context, id, _ string) error {
	f.done[id] = "failed"
	return nil
}
func (f *fakeOutbox) RetryEmail(_ context.Context, id, _ string, at time.Time) error {
	if wait := time.Until(at); wait < 9*time.Second || wait > 11*time.Second {
		return errors.New("the second retry should wait 10 seconds")
	}
	f.done[id] = "retry"
	return nil
}
func (f *fakeOutbox) TidyEmails(context.Context) (int64, error) { return 0, nil }

type fakeSender map[string]error

func (f fakeSender) SendEmail(_ context.Context, id string, _ Email) error { return f[id] }

func TestMailer_SendsRetriesAndGivesUp(t *testing.T) {
	box := &fakeOutbox{done: map[string]string{}}
	for _, id := range []string{"ok", "down", "bad"} {
		box.due = append(box.due, QueuedEmail{ID: id, Attempts: 2})
	}
	sender := fakeSender{"down": errors.New("timeout"), "bad": ErrEmailRefused}
	if err := NewMailer(box, sender, testLog()).RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if box.done["ok"] != "sent" || box.done["down"] != "retry" || box.done["bad"] != "failed" {
		t.Errorf("unexpected: %v", box.done)
	}
	if got := emailBackoff(100); got != 10*time.Minute {
		t.Errorf("the wait should stop growing at 10 minutes, got %s", got)
	}
}

func TestEmails_EscapeWhatPeopleType(t *testing.T) {
	who := BusinessIdentity{Name: "<b>Ada</b>", Email: "ada@inlet.example", BusinessName: "<script>x</script>"}
	e := Emails{PublicURL: "https://inlet.example/"}.Invite("bob@inlet.example", "tok", who, BusinessOwner)
	if strings.Contains(e.HTML, "<script>") || strings.Contains(e.HTML, "<b>") {
		t.Error("names must be escaped in the HTML")
	}
	if !strings.Contains(e.Text, "https://inlet.example/join#tok") || !strings.Contains(e.HTML, `href="https://inlet.example/join#tok"`) {
		t.Errorf("the link is missing or changed: %s", e.HTML)
	}
}
