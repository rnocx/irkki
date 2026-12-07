package ui

import (
	"embed"
	"fyne.io/fyne/v2"
	"sync"
)

//go:embed fonts/*
var bundledFontFiles embed.FS
var bundledFontNames = []string{"Built-in Mono", "Iosevka Term", "JetBrains Mono", "Fira Code", "Cascadia Code"}
var fontPaths = map[string]string{"Iosevka Term": "IosevkaTerm-Regular.ttf", "JetBrains Mono": "JetBrainsMono-Regular.ttf", "Fira Code": "FiraCode-Regular.ttf", "Cascadia Code": "CascadiaCode-Regular.ttf"}

var fontCache = map[string]fyne.Resource{}
var fontCacheMu sync.Mutex

func bundledFont(name string) (fyne.Resource, error) {
	fontCacheMu.Lock()
	defer fontCacheMu.Unlock()
	if resource := fontCache[name]; resource != nil {
		return resource, nil
	}
	path := fontPaths[name]
	if path == "" {
		return nil, nil
	}
	data, err := bundledFontFiles.ReadFile("fonts/" + path)
	if err != nil {
		return nil, err
	}
	resource, err := fontResource(path, data)
	if err == nil {
		fontCache[name] = resource
	}
	return resource, err
}
