package application_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application/assistanttest"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/authz"
)

// say delivers a customer's text one minute after the previous one.
func (e *env) say(t *testing.T, id, text string) {
	t.Helper()
	e.clock.Advance(time.Minute)
	e.receive(t, e.biz, id, customer, domain.KindText, text)
}

func (e *env) conv(t *testing.T) domain.Conversation {
	t.Helper()
	var out domain.Conversation
	for _, c := range e.store.Conversations {
		if c.BusinessID == e.biz && c.CustomerPhone == customer && (out.ID == uuid.Nil || c.OpenedAt.After(out.OpenedAt)) {
			out = c
		}
	}
	if out.ID == uuid.Nil {
		t.Fatal("no conversation")
	}
	return out
}

func (e *env) inbox(t *testing.T, p identity.Principal, status string) application.InboxPage {
	t.Helper()
	page, err := e.svc.Inbox(context.Background(), p, e.biz, application.InboxQuery{Status: status})
	if err != nil {
		t.Fatal(err)
	}
	return page
}

func TestTeamTakesRepliesAndReleases(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	e.connect(t, e.biz)
	e.say(t, "wa-1", "hola")
	e.say(t, "wa-2", "HUMANO")
	c := e.conv(t)
	if c.Status != domain.ConversationHuman || !c.Waiting() {
		t.Fatalf("not handed off: %+v", c)
	}
	if e.notifier.Count() != 1 {
		t.Fatalf("team told %d times", e.notifier.Count())
	}

	// Any member sees it waiting, with the last message; another business's owner does not.
	page := e.inbox(t, e.prof, application.InboxWaiting)
	if page.Waiting != 1 || len(page.Items) != 1 || page.Items[0].Conversation.ID != c.ID {
		t.Fatalf("waiting page: %+v", page)
	}
	if it := page.Items[0]; it.LastAuthor != domain.AuthorAssistant || !strings.Contains(it.Last.Body, "equipo") {
		t.Fatalf("last message: %+v", it)
	}
	if _, err := e.svc.Inbox(ctx, identity.Principal{UserID: uuid.New()}, e.biz, application.InboxQuery{}); !errors.Is(err, authz.ErrNotFound) {
		t.Fatalf("stranger: %v", err)
	}
	if _, err := e.svc.InboxConversation(ctx, e.owner, e.other, c.ID); !errors.Is(err, application.ErrNotFound) {
		t.Fatalf("conversation through another business: %v", err)
	}
	if _, err := e.svc.Inbox(ctx, e.owner, e.biz, application.InboxQuery{Status: "NOPE"}); err == nil {
		t.Fatal("bad status accepted")
	}

	// The professional takes it; the owner needs force to take it from them.
	got, err := e.svc.TakeConversation(ctx, e.prof, e.biz, c.ID, false)
	if err != nil || got.TakenBy != e.prof.UserID || got.TakenByName != "Pedro Barbero" || got.Waiting() {
		t.Fatalf("take: %+v %v", got, err)
	}
	if page := e.inbox(t, e.owner, ""); page.Waiting != 0 {
		t.Fatalf("still waiting: %+v", page)
	}
	if _, err := e.svc.TakeConversation(ctx, e.owner, e.biz, c.ID, false); !errors.Is(err, domain.ErrTakenByOther) {
		t.Fatalf("take without force: %v", err)
	}
	if _, err := e.svc.ReplyConversation(ctx, e.owner, e.biz, c.ID, "hola"); !errors.Is(err, domain.ErrTakenByOther) {
		t.Fatalf("reply to another's: %v", err)
	}
	if got, err := e.svc.TakeConversation(ctx, e.owner, e.biz, c.ID, true); err != nil || got.TakenBy != e.owner.UserID {
		t.Fatalf("take with force: %+v %v", got, err)
	}
	last := e.store.Audits[len(e.store.Audits)-1]
	if last.Action != application.AuditConversationTaken || last.Metadata["from_user"] != e.prof.UserID.String() {
		t.Fatalf("audit: %+v", last)
	}

	// The owner answers from the business's number; the assistant stays silent.
	n := len(e.gw.Messages())
	m, err := e.svc.ReplyConversation(ctx, e.owner, e.biz, c.ID, "  Hola, soy Ana. ¿Te ayudo con tu cita?\r\n ")
	if err != nil || m.Author() != domain.AuthorStaff || m.AuthorName != "Ana Dueña" {
		t.Fatalf("reply: %+v %v", m, err)
	}
	e.runJobs(t)
	sent := e.gw.Messages()
	if len(sent) != n+1 || sent[n].Text != "Hola, soy Ana. ¿Te ayudo con tu cita?" || sent[n].To != customer {
		t.Fatalf("sent: %+v", sent[n:])
	}
	e.say(t, "wa-3", "sí, para mañana")
	if len(e.gw.Messages()) != n+1 {
		t.Fatal("the assistant answered a conversation of the team")
	}
	v, err := e.svc.InboxConversation(ctx, e.recep, e.biz, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	var authors []domain.Author
	for _, m := range v.Messages {
		authors = append(authors, m.Author())
	}
	if len(authors) < 3 || authors[len(authors)-2] != domain.AuthorStaff || authors[len(authors)-1] != domain.AuthorCustomer {
		t.Fatalf("authors: %v", authors)
	}

	// Reception gives it back: the customer is told and the menu answers again.
	got, err = e.svc.ReleaseConversation(ctx, e.recep, e.biz, c.ID)
	if err != nil || got.Status != domain.ConversationBot || got.TakenBy != uuid.Nil {
		t.Fatalf("release: %+v %v", got, err)
	}
	e.runJobs(t)
	sent = e.gw.Messages()
	if !strings.Contains(sent[len(sent)-1].Text, "Te vuelve a atender el asistente") {
		t.Fatalf("release notice: %+v", sent[len(sent)-1])
	}
	if _, err := e.svc.ReleaseConversation(ctx, e.recep, e.biz, c.ID); !errors.Is(err, domain.ErrNotTaken) {
		t.Fatalf("release twice: %v", err)
	}
	n = len(e.gw.Messages())
	e.say(t, "wa-4", "1")
	if sent := e.gw.Messages(); len(sent) != n+1 || !strings.Contains(sent[n].Text, "servicios") {
		t.Fatalf("the assistant did not resume: %+v", sent[n:])
	}
}

func TestHandoffNoticeOncePerWindow(t *testing.T) {
	e := newEnv(t, nil)
	e.connect(t, e.biz)
	e.say(t, "wa-1", "HUMANO")
	e.say(t, "wa-2", "INICIAR")
	e.say(t, "wa-3", "HUMANO")
	if e.notifier.Count() != 1 {
		t.Fatalf("told %d times in the window", e.notifier.Count())
	}
	e.clock.Advance(domain.HandoffNoticeEvery)
	e.say(t, "wa-4", "INICIAR")
	e.say(t, "wa-5", "HUMANO")
	if e.notifier.Count() != 2 {
		t.Fatalf("told %d times after the window", e.notifier.Count())
	}

	// A failed email frees the claim: the retry sends it.
	e.clock.Advance(domain.HandoffNoticeEvery)
	e.say(t, "wa-6", "INICIAR")
	if err := e.svc.ProcessConversation(context.Background(), e.biz, e.conv(t).ID); err != nil {
		t.Fatal(err)
	}
	e.notifier.Err = errors.New("smtp down")
	if err := e.svc.ReceiveMessage(context.Background(), domain.Inbound{Instance: domain.InstanceName(e.biz), WAMessageID: "wa-7", From: customer, Kind: domain.KindText, Text: "HUMANO"}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	jobs := e.store.TakeJobs()
	for _, j := range jobs {
		if j.Kind == "process" {
			if err := e.svc.ProcessConversation(ctx, j.BusinessID, j.ConversationID); err != nil {
				t.Fatal(err)
			}
		}
	}
	notify := e.store.JobsOf("notify")
	if len(notify) != 1 {
		t.Fatalf("notify jobs: %+v", notify)
	}
	if err := e.svc.NotifyHandoff(ctx, e.biz, notify[0].ConversationID); err == nil {
		t.Fatal("a failed email must fail the job")
	}
	if !e.conv(t).HandoffNotifiedAt.Before(e.clock.Now().Add(-time.Minute)) {
		t.Fatal("the claim was kept after a failure")
	}
	if err := e.svc.NotifyHandoff(ctx, e.biz, notify[0].ConversationID); err != nil || e.notifier.Count() != 3 {
		t.Fatalf("retry: %v, told %d", err, e.notifier.Count())
	}

	// Taken before the job runs: nothing is sent.
	c := e.conv(t)
	c.HandoffNotifiedAt = time.Time{}
	_ = e.store.WithinTx(ctx, func(tx application.Tx) error { return tx.SaveConversation(ctx, c) })
	if _, err := e.svc.TakeConversation(ctx, e.owner, e.biz, c.ID, false); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.NotifyHandoff(ctx, e.biz, c.ID); err != nil || e.notifier.Count() != 3 {
		t.Fatalf("taken: %v, told %d", err, e.notifier.Count())
	}
}

func TestReplyRules(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	e.connect(t, e.biz)
	e.say(t, "wa-1", "hola")
	c := e.conv(t)
	var verr *application.ValidationError
	if _, err := e.svc.ReplyConversation(ctx, e.owner, e.biz, c.ID, "  \n "); !errors.As(err, &verr) || verr.Fields[0].Code != application.CodeRequired {
		t.Fatalf("empty: %v", err)
	}
	if _, err := e.svc.ReplyConversation(ctx, e.owner, e.biz, c.ID, strings.Repeat("a", application.MaxStaffText+1)); !errors.As(err, &verr) || verr.Fields[0].Code != application.CodeTooLong {
		t.Fatalf("too long: %v", err)
	}
	if _, err := e.svc.ReplyConversation(ctx, e.owner, e.biz, uuid.New(), "hola"); !errors.Is(err, application.ErrNotFound) {
		t.Fatalf("unknown: %v", err)
	}
	if _, err := e.svc.ReleaseConversation(ctx, e.owner, e.biz, c.ID); !errors.Is(err, domain.ErrNotTaken) {
		t.Fatalf("release a conversation of the assistant: %v", err)
	}

	// Writing to a conversation of the assistant takes it (no email: someone is on it).
	if _, err := e.svc.ReplyConversation(ctx, e.recep, e.biz, c.ID, "Hola, te escribe Rita"); err != nil {
		t.Fatal(err)
	}
	if c := e.conv(t); c.Status != domain.ConversationHuman || c.TakenBy != e.recep.UserID || c.TakenByName != "Rita Recepción" {
		t.Fatalf("not taken: %+v", c)
	}
	if len(e.store.JobsOf("notify")) != 0 {
		t.Fatal("a notice for a conversation the team took")
	}

	// STOP: no one writes to the number.
	e.say(t, "wa-2", "STOP")
	if _, err := e.svc.ReplyConversation(ctx, e.recep, e.biz, c.ID, "¿Seguro?"); !errors.Is(err, application.ErrOptedOut) {
		t.Fatalf("opted out: %v", err)
	}
	if v, err := e.svc.InboxConversation(ctx, e.recep, e.biz, c.ID); err != nil || !v.OptedOut {
		t.Fatalf("view: %+v %v", v.OptedOut, err)
	}
	e.say(t, "wa-3", "INICIAR")

	// Closed: refused; the number off: refused.
	e.clock.Advance(25 * time.Hour)
	if err := e.svc.Retention(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.ReplyConversation(ctx, e.recep, e.biz, c.ID, "hola"); !errors.Is(err, domain.ErrConversationClosed) {
		t.Fatalf("closed: %v", err)
	}
	if _, err := e.svc.TakeConversation(ctx, e.recep, e.biz, c.ID, false); !errors.Is(err, domain.ErrConversationClosed) {
		t.Fatalf("take closed: %v", err)
	}
	e.say(t, "wa-4", "hola de nuevo")
	open := e.conv(t)
	if err := e.svc.Unlink(ctx, e.owner, e.biz); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.ReplyConversation(ctx, e.recep, e.biz, open.ID, "hola"); !errors.Is(err, application.ErrNotLinked) {
		t.Fatalf("unlinked: %v", err)
	}
}

func TestInboxPages(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	e.connect(t, e.biz)
	phones := []string{"+573001110001", "+573001110002", "+573001110003", "+573001110004", "+573001110005"}
	for i, p := range phones {
		e.clock.Advance(time.Minute)
		text := "hola"
		if i > 0 { // all but the first wait for a person
			text = "HUMANO"
		}
		e.receive(t, e.biz, "wa-"+p, p, domain.KindText, text)
	}
	// Someone takes 4: WAITING is 5, 3 and 2, with a taken one in between.
	for _, c := range e.store.Conversations {
		if c.CustomerPhone == "+573001110004" {
			if _, err := e.svc.TakeConversation(ctx, e.owner, e.biz, c.ID, false); err != nil {
				t.Fatal(err)
			}
		}
	}
	e.clock.Advance(time.Minute)
	e.receive(t, e.other, "wa-x", customer, domain.KindText, "hola") // another business: never listed

	var seen []string
	q := application.InboxQuery{Limit: 2}
	for {
		page, err := e.svc.Inbox(ctx, e.owner, e.biz, q)
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range page.Items {
			seen = append(seen, it.Conversation.CustomerPhone)
		}
		if page.Next == nil {
			break
		}
		q.After = page.Next
	}
	if strings.Join(seen, ",") != "+573001110005,+573001110004,+573001110003,+573001110002,+573001110001" {
		t.Fatalf("pages: %v", seen)
	}
	// WAITING reads on until the page is full, and the next page starts right after its last
	// conversation (none skipped).
	seen = nil
	q = application.InboxQuery{Status: application.InboxWaiting, Limit: 2}
	pages := 0
	for {
		page, err := e.svc.Inbox(ctx, e.owner, e.biz, q)
		if err != nil || page.Waiting != 3 || len(page.Items) > 2 {
			t.Fatalf("waiting: %+v %v", page, err)
		}
		for _, it := range page.Items {
			seen = append(seen, it.Conversation.CustomerPhone)
		}
		pages++
		if page.Next == nil {
			break
		}
		q.After = page.Next
	}
	if strings.Join(seen, ",") != "+573001110005,+573001110003,+573001110002" || pages > 3 {
		t.Fatalf("waiting pages: %v (%d)", seen, pages)
	}
}

func TestModelHandOffTellsTheTeamAndSeesTheTeam(t *testing.T) {
	e := newAIEnv(t, nil)
	ctx := context.Background()
	e.model.Script = []assistanttest.Step{{Calls: []assistanttest.ToolCall{{Name: application.ToolHandOff, Input: `{"motivo":"queja"}`}}}, {Text: "Te paso con el equipo."}}
	e.receive(t, e.biz, "wa-1", customer, domain.KindText, "quiero poner una queja")
	if e.notifier.Count() != 1 {
		t.Fatalf("team told %d times", e.notifier.Count())
	}
	c := e.conversation(t)
	if _, err := e.svc.ReplyConversation(ctx, e.owner, e.biz, c.ID, "Hola, lamento lo ocurrido"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.ReleaseConversation(ctx, e.owner, e.biz, c.ID); err != nil {
		t.Fatal(err)
	}
	e.runJobs(t)
	e.model.Script = []assistanttest.Step{{Text: "¡Con gusto!"}}
	e.clock.Advance(time.Minute)
	e.receive(t, e.biz, "wa-2", customer, domain.KindText, "gracias, ¿y mañana tienen cupo?")
	var found bool
	for _, x := range e.model.LastTurn().History {
		if !x.FromCustomer && strings.Contains(x.Text, "[Ana Dueña, del equipo del negocio, le escribió:] Hola, lamento lo ocurrido") {
			found = true
		}
	}
	if !found {
		t.Fatalf("history: %+v", e.model.LastTurn().History)
	}
}
