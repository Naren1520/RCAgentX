// Package support is the chat on the Contact page: a visitor gives a name
// and an email and asks an assistant about the product.
//
// Nobody here is signed in, so the rules are strict:
//
//   - A chat is opened only with the random secret its browser was given, or
//     by someone signed in with the chat's own email address. Typing an email
//     address proves nothing, so it never opens someone else's chat.
//   - What a visitor types is only ever a message to answer. It is never
//     added to the assistant's instructions.
//   - Every limit is enforced here, in the database, so it holds however
//     many copies of the API are running.
package support

import (
	"context"
	"errors"
	"log/slog"
	"net/mail"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"rcagentx/packages/common/apperr"
	"rcagentx/packages/common/authn"
	"rcagentx/packages/common/secret"
)

const (
	roleVisitor   = "visitor"
	roleAssistant = "assistant"

	tokenPrefix = "rcs_"

	maxNameRunes    = 80
	maxMessageRunes = 1000
	// A chat longer than this is handed to a person.
	maxChatMessages = 300
	// How much of a chat the assistant is shown.
	historyTurns = 24
	// New chats one email address may start in a day.
	maxChatsPerEmailPerDay = 5
	// Browsers that may hold one chat open.
	maxTokensPerChat = 5
	// How long one answer may hold its chat.
	replyLock = 75 * time.Second
	// Chats nobody has written in for this long are deleted.
	keepFor = 180 * 24 * time.Hour
)

// Chat is what a visitor sees of their own chat.
type Chat struct {
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`

	id string
}

// Message is one line of a chat.
type Message struct {
	ID        int64     `json:"id"`
	Role      string    `json:"role"`
	Body      string    `json:"body"`
	ShowForm  bool      `json:"show_form"`
	CreatedAt time.Time `json:"created_at"`
}

var (
	errNoChat = apperr.Unauthorized("This chat is no longer available. Start a new one.")
	errBusy   = apperr.New(429, "reply_pending", "Wait for the answer to your last message.")
)

// Service holds the support chat rules.
type Service struct {
	db        *pgxpool.Pool
	assistant Assistant // nil when no model key is configured
	dailyCap  int
}

// NewService takes the most answers the assistant may write in 24 hours
// across all chats, which caps what a flood of messages can cost.
func NewService(db *pgxpool.Pool, assistant Assistant, dailyCap int) *Service {
	return &Service{db: db, assistant: assistant, dailyCap: dailyCap}
}

// Enabled reports whether the chat can be offered.
func (s *Service) Enabled() bool { return s.assistant != nil }

func (s *Service) requireEnabled() error {
	if !s.Enabled() {
		return apperr.New(503, "support_chat_off", "The chat is not available. Please use the contact form.")
	}
	return nil
}

// CleanName checks a visitor's name.
func CleanName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if n := utf8.RuneCountInString(name); n < 1 || n > maxNameRunes {
		return "", apperr.Invalid("Enter your name, up to 80 characters.")
	}
	for _, r := range name {
		if unicode.IsControl(r) || r == '<' || r == '>' {
			return "", apperr.Invalid("Your name contains characters that are not allowed.")
		}
	}
	return name, nil
}

// CleanEmail checks an address and returns it in lower case.
func CleanEmail(email string) (string, error) {
	email = strings.TrimSpace(email)
	invalid := apperr.Invalid("Enter a valid email address.")
	if len(email) < 3 || len(email) > 254 {
		return "", invalid
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Name != "" || addr.Address != email {
		return "", invalid
	}
	at := strings.LastIndexByte(email, '@')
	if domain := email[at+1:]; !strings.Contains(domain, ".") || strings.ContainsAny(email, " \t\r\n\"<>") {
		return "", invalid
	}
	return strings.ToLower(email), nil
}

// CleanMessage checks what a visitor typed.
func CleanMessage(text string) (string, error) {
	text = strings.Map(func(r rune) rune {
		if r == '\n' {
			return r
		}
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, strings.ReplaceAll(text, "\r\n", "\n"))
	text = strings.TrimSpace(text)
	switch n := utf8.RuneCountInString(text); {
	case n == 0:
		return "", apperr.Invalid("Type a message first.")
	case n > maxMessageRunes:
		return "", apperr.Invalid("That message is too long. Keep it under 1000 characters.")
	}
	return text, nil
}

// Start opens a chat for a visitor. signedIn is the caller's account when
// they sent a valid sign-in with the request, and nil otherwise. Someone
// signed in with the same email address gets their earlier chat back; anyone
// else gets a new, empty one, because an address alone proves nothing.
func (s *Service) Start(ctx context.Context, name, email string, signedIn *authn.User) (string, Chat, []Message, error) {
	if err := s.requireEnabled(); err != nil {
		return "", Chat{}, nil, err
	}
	name, err := CleanName(name)
	if err != nil {
		return "", Chat{}, nil, err
	}
	email, err = CleanEmail(email)
	if err != nil {
		return "", Chat{}, nil, err
	}
	owner := signedIn != nil && strings.EqualFold(signedIn.Email, email)

	token, err := secret.NewToken(tokenPrefix)
	if err != nil {
		return "", Chat{}, nil, apperr.Internal(err)
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return "", Chat{}, nil, apperr.Internal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var chat Chat
	found := false
	if owner {
		err = tx.QueryRow(ctx,
			`update public.support_chats set user_id = $2::uuid
			  where id = (select id from public.support_chats where email = $1
			               order by last_message_at desc limit 1)
			  returning id::text, name, email, created_at`,
			email, signedIn.ID.String()).Scan(&chat.id, &chat.Name, &chat.Email, &chat.CreatedAt)
		switch {
		case err == nil:
			found = true
		case !errors.Is(err, pgx.ErrNoRows):
			return "", Chat{}, nil, apperr.Internal(err)
		}
	}
	if !found {
		var recent int
		if err := tx.QueryRow(ctx,
			`select count(*) from public.support_chats
			  where email = $1 and created_at > now() - interval '24 hours'`, email).Scan(&recent); err != nil {
			return "", Chat{}, nil, apperr.Internal(err)
		}
		if recent >= maxChatsPerEmailPerDay {
			return "", Chat{}, nil, apperr.New(429, "too_many_chats",
				"Too many chats were started with this email today. Please use the contact form.")
		}
		var userID *string
		if owner {
			id := signedIn.ID.String()
			userID = &id
		}
		if err := tx.QueryRow(ctx,
			`insert into public.support_chats (name, email, user_id) values ($1, $2, $3::uuid)
			 returning id::text, name, email, created_at`,
			name, email, userID).Scan(&chat.id, &chat.Name, &chat.Email, &chat.CreatedAt); err != nil {
			return "", Chat{}, nil, apperr.Internal(err)
		}
	}

	if _, err := tx.Exec(ctx,
		`insert into public.support_chat_tokens (token_hash, chat_id) values ($1, $2::uuid)`,
		secret.Hash(token), chat.id); err != nil {
		return "", Chat{}, nil, apperr.Internal(err)
	}
	// Keep only the newest few keys, so old browsers drop off.
	if _, err := tx.Exec(ctx,
		`delete from public.support_chat_tokens where chat_id = $1::uuid and token_hash not in (
		     select token_hash from public.support_chat_tokens where chat_id = $1::uuid
		      order by created_at desc limit $2)`, chat.id, maxTokensPerChat); err != nil {
		return "", Chat{}, nil, apperr.Internal(err)
	}
	messages := []Message{}
	if found {
		if messages, err = listMessages(ctx, tx, chat.id); err != nil {
			return "", Chat{}, nil, apperr.Internal(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return "", Chat{}, nil, apperr.Internal(err)
	}
	return token, chat, messages, nil
}

// Open returns the chat a browser's key belongs to, with its messages.
func (s *Service) Open(ctx context.Context, token string) (Chat, []Message, error) {
	if err := s.requireEnabled(); err != nil {
		return Chat{}, nil, err
	}
	chat, err := s.byToken(ctx, token)
	if err != nil {
		return Chat{}, nil, err
	}
	messages, err := listMessages(ctx, s.db, chat.id)
	if err != nil {
		return Chat{}, nil, apperr.Internal(err)
	}
	return chat, messages, nil
}

// Delete removes a visitor's own chat and everything in it.
func (s *Service) Delete(ctx context.Context, token string) error {
	chat, err := s.byToken(ctx, token)
	if err != nil {
		return err
	}
	if _, err := s.db.Exec(ctx, `delete from public.support_chats where id = $1::uuid`, chat.id); err != nil {
		return apperr.Internal(err)
	}
	return nil
}

// Send stores a visitor's message and returns it with the assistant's
// answer. The visitor always gets an answer: when the assistant cannot write
// one, a fixed sentence points them to the contact form instead.
func (s *Service) Send(ctx context.Context, token, text string) (Message, Message, error) {
	if err := s.requireEnabled(); err != nil {
		return Message{}, Message{}, err
	}
	text, err := CleanMessage(text)
	if err != nil {
		return Message{}, Message{}, err
	}
	chat, err := s.byToken(ctx, token)
	if err != nil {
		return Message{}, Message{}, err
	}

	// One answer at a time per chat. The hold lapses by itself if this
	// process dies before letting go.
	var count int
	err = s.db.QueryRow(ctx,
		`update public.support_chats set replying_until = now() + make_interval(secs => $2)
		  where id = $1::uuid and (replying_until is null or replying_until < now())
		  returning messages`, chat.id, replyLock.Seconds()).Scan(&count)
	if errors.Is(err, pgx.ErrNoRows) {
		return Message{}, Message{}, errBusy
	}
	if err != nil {
		return Message{}, Message{}, apperr.Internal(err)
	}
	// What follows must finish even if the visitor closes the page.
	bg := context.WithoutCancel(ctx)
	defer func() {
		if _, err := s.db.Exec(bg,
			`update public.support_chats set replying_until = null where id = $1::uuid`, chat.id); err != nil {
			slog.Warn("support: release chat", "err", err)
		}
	}()

	asked, err := s.add(bg, chat.id, roleVisitor, text, false)
	if err != nil {
		return Message{}, Message{}, apperr.Internal(err)
	}
	answer := s.answer(ctx, chat.id, count)
	replied, err := s.add(bg, chat.id, roleAssistant, answer.Text, answer.ShowForm)
	if err != nil {
		return Message{}, Message{}, apperr.Internal(err)
	}
	return asked, replied, nil
}

// answer never fails: every problem becomes a fixed, safe reply.
func (s *Service) answer(ctx context.Context, chatID string, count int) Answer {
	if count >= maxChatMessages {
		return Answer{Text: replyChatFull, ShowForm: true}
	}
	var today int
	if err := s.db.QueryRow(ctx,
		`select count(*) from public.support_messages
		  where role = 'assistant' and created_at > now() - interval '24 hours'`).Scan(&today); err != nil {
		slog.Error("support: count answers", "err", err)
		return Answer{Text: replyUnavailable, ShowForm: true}
	}
	if today >= s.dailyCap {
		slog.Warn("support: daily answer cap reached", "cap", s.dailyCap)
		return Answer{Text: replyUnavailable, ShowForm: true}
	}

	rows, err := s.db.Query(ctx,
		`select role, body from (
		     select id, role, body from public.support_messages
		      where chat_id = $1::uuid order by id desc limit $2) recent
		  order by id`, chatID, historyTurns)
	if err != nil {
		slog.Error("support: read history", "err", err)
		return Answer{Text: replyUnavailable, ShowForm: true}
	}
	turns, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Turn, error) {
		var t Turn
		return t, row.Scan(&t.Role, &t.Text)
	})
	if err != nil {
		slog.Error("support: read history", "err", err)
		return Answer{Text: replyUnavailable, ShowForm: true}
	}

	answer, err := s.assistant.Reply(ctx, turns)
	if err != nil {
		// The cause is logged; the message itself is not.
		slog.Error("support: assistant failed", "err", err)
		return Answer{Text: replyUnavailable, ShowForm: true}
	}
	return answer
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func listMessages(ctx context.Context, db querier, chatID string) ([]Message, error) {
	rows, err := db.Query(ctx,
		`select id, role, body, show_form, created_at from public.support_messages
		  where chat_id = $1::uuid order by id limit $2`, chatID, maxChatMessages+50)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Message, error) {
		var m Message
		return m, row.Scan(&m.ID, &m.Role, &m.Body, &m.ShowForm, &m.CreatedAt)
	})
	if out == nil {
		out = []Message{}
	}
	return out, err
}

func (s *Service) add(ctx context.Context, chatID, role, body string, showForm bool) (Message, error) {
	m := Message{Role: role, Body: body, ShowForm: showForm}
	err := s.db.QueryRow(ctx,
		`with added as (
		     insert into public.support_messages (chat_id, role, body, show_form)
		     values ($1::uuid, $2, $3, $4) returning id, created_at),
		 touched as (
		     update public.support_chats set messages = messages + 1, last_message_at = now()
		      where id = $1::uuid)
		 select id, created_at from added`, chatID, role, body, showForm).Scan(&m.ID, &m.CreatedAt)
	return m, err
}

func (s *Service) byToken(ctx context.Context, token string) (Chat, error) {
	if !strings.HasPrefix(token, tokenPrefix) || len(token) > 128 {
		return Chat{}, errNoChat
	}
	var c Chat
	err := s.db.QueryRow(ctx,
		`select c.id::text, c.name, c.email, c.created_at
		   from public.support_chat_tokens t
		   join public.support_chats c on c.id = t.chat_id
		  where t.token_hash = $1`, secret.Hash(token)).Scan(&c.id, &c.Name, &c.Email, &c.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Chat{}, errNoChat
	}
	if err != nil {
		return Chat{}, apperr.Internal(err)
	}
	return c, nil
}

// Sweep deletes chats nobody has written in for a long time, so what
// visitors told us is not kept for ever.
func (s *Service) Sweep(ctx context.Context) {
	t := time.NewTicker(6 * time.Hour)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if _, err := s.db.Exec(ctx,
				`delete from public.support_chats where last_message_at < now() - make_interval(secs => $1)`,
				keepFor.Seconds()); err != nil {
				slog.Warn("support sweep failed", "err", err)
			}
		}
	}
}
