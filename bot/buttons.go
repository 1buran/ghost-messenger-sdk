package bot

import (
	"errors"
	"fmt"
	"html"
	"strings"
	"unicode"

	"github.com/1buran/ghost-messenger/domain"
)

const (
	maxButtonLabel   = 64
	maxButtonCommand = 256
)

// ButtonVariant selects the accent color of a button.
type ButtonVariant string

// Button accent variants. The zero value and ButtonDefault use the bot accent.
const (
	ButtonDefault ButtonVariant = "default"
	ButtonSuccess ButtonVariant = "success"
	ButtonDanger  ButtonVariant = "danger"
	ButtonNeutral ButtonVariant = "neutral"
)

// Button is one quick-command button embedded in an HTML message of a bot.
type Button struct {
	// Label is the text shown on the button. It must be non-empty and fit on a
	// single line.
	Label string
	// Command is the bot command sent when the user clicks the button. It must
	// start with a slash and name a registered bot command.
	Command string
	// Variant selects the accent color of the button. The zero value uses the
	// bot accent; ButtonSuccess, ButtonDanger and ButtonNeutral pick another
	// one.
	Variant ButtonVariant
}

// ButtonsHTML validates the buttons and renders them as an HTML row to embed
// in a message sent with SendHTML. A command must name a command registered on
// the bot, so a button can only send a known command. The label and the
// command are HTML-escaped; the client sends the command as a typed bot
// command, the same way a command selected from the bot menu is sent.
func (b *Bot) ButtonsHTML(buttons ...Button) (string, error) {
	if len(buttons) == 0 {
		return "", errors.New("failed to render buttons: no buttons")
	}

	var buf strings.Builder
	buf.Grow(32 + len(buttons)*96)
	buf.WriteString(`<div class="bot-buttons">`)
	for i, button := range buttons {
		label, command, err := b.validateButton(button)
		if err != nil {
			return "", fmt.Errorf("failed to render button %d: %w", i, err)
		}
		variant, err := buttonVariantClass(button.Variant)
		if err != nil {
			return "", fmt.Errorf("failed to render button %d: %w", i, err)
		}

		buf.WriteString(`<button type="button" class="bot-button`)
		if variant != "" {
			buf.WriteString(" ")
			buf.WriteString(variant)
		}
		buf.WriteString(`" value="`)
		buf.WriteString(html.EscapeString(command))
		buf.WriteString(`">`)
		buf.WriteString(html.EscapeString(label))
		buf.WriteString(`</button>`)
	}
	buf.WriteString(`</div>`)

	return buf.String(), nil
}

// buttonVariantClass validates variant and returns the extra CSS class of the
// button, or an empty string for the default accent.
func buttonVariantClass(variant ButtonVariant) (string, error) {
	switch variant {
	case "", ButtonDefault:
		return "", nil
	case ButtonSuccess, ButtonDanger, ButtonNeutral:
		return string(variant), nil
	default:
		return "", fmt.Errorf("button variant %q is unknown", variant)
	}
}

func (b *Bot) validateButton(button Button) (label, command string, err error) {
	label = strings.TrimSpace(button.Label)
	switch {
	case label == "":
		return "", "", errors.New("button label is empty")
	case len(label) > maxButtonLabel:
		return "", "", fmt.Errorf("button label is too long: %d bytes, max %d",
			len(label), maxButtonLabel)
	}
	for _, r := range label {
		if unicode.IsControl(r) {
			return "", "", errors.New("button label contains a control character")
		}
	}

	command = strings.TrimSpace(button.Command)
	switch {
	case command == "":
		return "", "", errors.New("button command is empty")
	case len(command) > maxButtonCommand:
		return "", "", fmt.Errorf("button command is too long: %d bytes, max %d",
			len(command), maxButtonCommand)
	}
	if err := validateButtonCommand(command); err != nil {
		return "", "", err
	}

	name, _, _ := strings.Cut(command, " ")
	if !domain.IsBotCommandName(name) {
		return "", "", fmt.Errorf("button command %q has an invalid name", name)
	}
	if b.handlers == nil || b.handlers.Get(name) == nil {
		return "", "", fmt.Errorf("button command %q is not registered", name)
	}

	return label, command, nil
}

// validateButtonCommand expects a slash command trimmed of surrounding space:
// words separated by single spaces, without control characters or other
// whitespace.
func validateButtonCommand(command string) error {
	if command[0] != '/' {
		return fmt.Errorf("button command %q must start with a slash", command)
	}
	if command == "/" {
		return errors.New("button command has no name")
	}

	space := false
	for _, r := range command {
		switch {
		case r == ' ':
			if space {
				return errors.New("button command contains repeated spaces")
			}
			space = true
		case unicode.IsSpace(r) || unicode.IsControl(r):
			return errors.New("button command contains an unsupported whitespace or control character")
		default:
			space = false
		}
	}
	return nil
}
