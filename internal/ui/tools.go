package ui

import (
	"fmt"
	"fyne.io/fyne/v2/dialog"
	"github.com/rnocx/irkki/internal/irc"
)

func (v *view) toolCommand(text string) bool {
	return v.toolCommandAt(v.target, text)
}
func (v *view) toolCommandAt(origin, text string) bool {
	action, handled, err := irc.ParseTool(origin, text)
	if !handled {
		return false
	}
	if err != nil {
		dialog.ShowError(err, v.w)
		return true
	}
	v.perform(func(c chatClient) error {
		tool, ok := c.(interface{ Tool(irc.ToolAction) error })
		if !ok {
			return fmt.Errorf("this backend does not support moderation/CTCP actions")
		}
		return tool.Tool(action)
	}, func() { v.finishInput(origin, text) })
	return true
}
