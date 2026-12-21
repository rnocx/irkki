package ui

import (
	"container/list"
	"fyne.io/fyne/v2"
	"time"
)

// Keep at most two full history windows per network. Reusing rows avoids text
// shaping and widget/theme allocation each time a conversation is revisited.
const maxCachedTranscriptRows = 2 * historyLimit

type messageRowKey struct {
	buffer, author, text                 string
	id                                   uint64
	at                                   time.Time
	action, highlight, timestamps, saved bool
	nickStyle                            string
}
type cachedTranscriptRow struct {
	key messageRowKey
	box *messageBox
}
type messageRowCache struct {
	rows  map[messageRowKey]*list.Element
	order *list.List
}

func (v *view) cachedMessageRow(line chatLine) fyne.CanvasObject {
	if v.rowCache == nil {
		v.rowCache = &messageRowCache{rows: map[messageRowKey]*list.Element{}, order: list.New()}
	}
	cache := v.rowCache
	key := messageRowKey{buffer: v.target, author: line.Author, text: line.Text, id: line.ID, at: line.At, action: line.Action, highlight: line.Highlight, timestamps: v.timestamps, saved: line.Saved, nickStyle: v.nickStyle()}
	if element := cache.rows[key]; element != nil {
		row := element.Value.(*cachedTranscriptRow)
		if !row.box.selectionOpen {
			row.box.line = line
			cache.order.MoveToFront(element)
			return row.box
		}
		cache.order.Remove(element)
		delete(cache.rows, key)
	}
	box := v.messageRow(line).(*messageBox)
	cache.remember(key, box)
	return box
}

func (cache *messageRowCache) remember(key messageRowKey, box *messageBox) {
	cache.rows[key] = cache.order.PushFront(&cachedTranscriptRow{key, box})
	for cache.order.Len() > maxCachedTranscriptRows {
		old := cache.order.Back()
		delete(cache.rows, old.Value.(*cachedTranscriptRow).key)
		cache.order.Remove(old)
	}
}

func (v *view) forgetCachedBuffer(buffer string) {
	if v.rowCache == nil {
		return
	}
	for key, element := range v.rowCache.rows {
		if key.buffer == buffer {
			delete(v.rowCache.rows, key)
			v.rowCache.order.Remove(element)
		}
	}
}
