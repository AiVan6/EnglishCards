package bot

import (
	"context"
	"log"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"englishcards/internal/auth"
	"englishcards/internal/study"
)

type Bot struct {
	API       *Client
	Pool      *pgxpool.Pool
	Study     *study.Service
	SaveUser  auth.UserSaver
	WebAppURL string
}

func (b *Bot) keyboard(text string) any {
	if !strings.HasPrefix(b.WebAppURL, "https://") {
		return nil // Telegram accepts only HTTPS Mini App URLs
	}
	return WebAppKeyboard(text, b.WebAppURL)
}

// Setup configures the menu button. Errors are logged, not fatal.
func (b *Bot) Setup(ctx context.Context) {
	if !strings.HasPrefix(b.WebAppURL, "https://") {
		log.Printf("bot: WEBAPP_URL is not an https URL, menu button and app buttons are disabled")
		return
	}
	if err := b.API.SetMenuButton(ctx, "Карточки", b.WebAppURL); err != nil {
		log.Printf("bot: set menu button: %v", err)
	}
}

// RunPolling receives updates via long polling until ctx is cancelled.
func (b *Bot) RunPolling(ctx context.Context) {
	var offset int64
	for ctx.Err() == nil {
		updates, err := b.API.GetUpdates(ctx, offset, 50)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Printf("bot: getUpdates: %v", err)
			sleep(ctx, 5*time.Second)
			continue
		}
		for _, u := range updates {
			offset = u.UpdateID + 1
			b.handle(ctx, u)
		}
	}
}

func (b *Bot) handle(ctx context.Context, u Update) {
	if m := u.MyChatMember; m != nil {
		// User blocked (kicked) or unblocked the bot.
		canMessage := m.NewChatMember.Status == "member"
		if _, err := b.Pool.Exec(ctx, `UPDATE users SET can_message=$2 WHERE id=$1`, m.From.ID, canMessage); err != nil {
			log.Printf("bot: update can_message: %v", err)
		}
		return
	}

	m := u.Message
	if m == nil || m.From == nil || m.Chat.Type != "private" {
		return
	}
	if !strings.HasPrefix(m.Text, "/start") {
		b.reply(ctx, m.Chat.ID, "Откройте приложение кнопкой ниже, чтобы добавить слова и повторять карточки.", "Открыть карточки")
		return
	}

	err := b.SaveUser(ctx, auth.TGUser{
		ID: m.From.ID, FirstName: m.From.FirstName, LastName: m.From.LastName,
		Username: m.From.Username, AllowsWriteToPM: true,
	})
	if err != nil {
		log.Printf("bot: save user: %v", err)
	}
	text := "Привет! Это приложение для изучения английских слов.\n\n" +
		"Добавляйте слова в словарь и повторяйте их на карточках. " +
		"Я буду напоминать о повторении несколько раз в день — настроить напоминания можно в личном кабинете."
	b.reply(ctx, m.Chat.ID, text, "Открыть приложение")
}

func (b *Bot) reply(ctx context.Context, chatID int64, text, button string) {
	if err := b.API.SendMessage(ctx, chatID, text, b.keyboard(button)); err != nil {
		log.Printf("bot: reply: %v", err)
	}
}

func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}
