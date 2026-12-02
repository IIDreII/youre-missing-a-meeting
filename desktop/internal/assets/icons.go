package assets

import (
	_ "embed"

	"fyne.io/fyne/v2"
)

//go:embed icon_normal.png
var icon_normal_data []byte

//go:embed icon_alerted.png
var icon_alerted_data []byte

func IconNormal() fyne.Resource {
	return fyne.NewStaticResource("icon_normal.png", icon_normal_data)
}

func IconAlerted() fyne.Resource {
	return fyne.NewStaticResource("icon_alerted.png", icon_alerted_data)
}

//go:embed icon_paused.png
var icon_paused_data []byte

// IconPaused is shown while alerts are paused, so the state is visible
// without opening the menu.
func IconPaused() fyne.Resource {
	return fyne.NewStaticResource("icon_paused.png", icon_paused_data)
}
