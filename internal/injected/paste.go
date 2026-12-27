package injected

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/share"
)

const messageBytes = 400

// ArtMessages preserves a row per API message. Reject the entire paste if
// splitting would corrupt a row or separate a colour code from its text.
func ArtMessages(text string) ([]string, error) {
	normalized, err := share.NormalizePaste(text)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(normalized) == "" {
		return nil, errors.New("paste is empty")
	}
	// A final newline terminates the last row, not an extra blank row.
	rows := strings.SplitN(strings.TrimSuffix(normalized, "\n"), "\n", share.MaxPasteMessages+1)
	if len(rows) > share.MaxPasteMessages {
		return nil, fmt.Errorf("art exceeds %d rows, upload it instead", share.MaxPasteMessages)
	}
	for i, row := range rows {
		if len(row) > messageBytes {
			return nil, fmt.Errorf("row %d is %d bytes (limit %d), shorten it or upload the art", i+1, len(row), messageBytes)
		}
		if row == "" {
			rows[i] = " "
		}
	}
	return rows, nil
}

func PasteEstimate(count int, spacing time.Duration) string {
	if count < 2 {
		return ""
	}
	return fmt.Sprintf("At least %s for %d messages. Rate limits may add time.", time.Duration(count-1)*spacing, count)
}
