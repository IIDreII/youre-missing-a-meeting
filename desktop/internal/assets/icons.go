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
