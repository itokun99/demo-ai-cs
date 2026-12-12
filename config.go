package main

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

type inboxConfig struct {
	id     int64
	secret string
}

type config struct {
	accountID      int64
	whatsapp       inboxConfig
	telegram       inboxConfig
	telegramToken  string
	knowledge      string
	widgetContacts widgetContacts
}

var botToken = regexp.MustCompile(`^[0-9]+:[A-Za-z0-9_-]+$`)

func readConfig() (config, error) {
	c := config{knowledge: os.Getenv("KNOWLEDGE_PATH")}
	for _, name := range []string{"AI_BASE_URL", "AI_MODEL", "AI_API_KEY", "KNOWLEDGE_PATH"} {
		if err := requireEnv(name); err != nil {
			return config{}, err
		}
	}
	var err error
	c.whatsapp, err = readInbox("CHATWOOT_INBOX_ID", "CHATWOOT_WEBHOOK_SECRET")
	if err != nil {
		return config{}, err
	}
	c.telegram, err = readInbox("TELEGRAM_CHATWOOT_INBOX_ID", "TELEGRAM_CHATWOOT_WEBHOOK_SECRET")
	if err != nil {
		return config{}, err
	}
	c.telegramToken = strings.TrimSpace(os.Getenv("TELEGRAM_BOT_TOKEN"))
	if (c.telegram.id > 0 || c.telegramToken != "") && (c.telegram.id == 0 || !botToken.MatchString(c.telegramToken)) {
		return config{}, fmt.Errorf("set TELEGRAM_BOT_TOKEN and the Telegram Chatwoot inbox together")
	}
	if c.whatsapp.id > 0 && c.whatsapp.id == c.telegram.id {
		return config{}, fmt.Errorf("WhatsApp and Telegram must use separate Chatwoot inboxes")
	}
	if c.whatsapp.id > 0 {
		for _, name := range []string{"WAHA_URL", "WAHA_WEBHOOK_SECRET", "WAHA_API_KEY"} {
			if err := requireEnv(name); err != nil {
				return config{}, err
			}
		}
	}
	if c.whatsapp.id > 0 || c.telegram.id > 0 {
		for _, name := range []string{"CHATWOOT_URL", "CHATWOOT_API_TOKEN"} {
			if err := requireEnv(name); err != nil {
				return config{}, err
			}
		}
		c.accountID, err = positiveEnv("CHATWOOT_ACCOUNT_ID")
		if err != nil {
			return config{}, err
		}
	}
	c.widgetContacts, err = newWidgetContacts(os.Getenv("CS_WHATSAPP_NUMBER"), os.Getenv("CS_TELEGRAM_USERNAME"))
	return c, err
}

func requireEnv(name string) error {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" || value == "REPLACE_ME" {
		return fmt.Errorf("set %s", name)
	}
	return nil
}

func positiveEnv(name string) (int64, error) {
	n, err := strconv.ParseInt(os.Getenv(name), 10, 64)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer", name)
	}
	return n, nil
}

func readInbox(idName, secretName string) (inboxConfig, error) {
	secret := strings.TrimSpace(os.Getenv(secretName))
	if os.Getenv(idName) == "" && secret == "" {
		return inboxConfig{}, nil
	}
	id, err := positiveEnv(idName)
	if err != nil {
		return inboxConfig{}, err
	}
	if err := requireEnv(secretName); err != nil {
		return inboxConfig{}, err
	}
	return inboxConfig{id: id, secret: secret}, nil
}
