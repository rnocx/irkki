package wallpaper

import "errors"

// ErrUnsupported means the desktop's wallpaper cannot be found on this system.
var ErrUnsupported = errors.New("the desktop wallpaper is not available on this system")
