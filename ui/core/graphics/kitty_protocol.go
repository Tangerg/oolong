package graphics

import "github.com/Tangerg/oolong/ui/core/ansi"

const (
	graphicsCommand = 'G'
	kittyStart      = ansi.APCIntroducer + string(graphicsCommand)
	kittyEnd        = ansi.ST
	wireIntegerBits = 32

	imageIDField      = "i"
	imageNumberField  = "I"
	placementField    = "p"
	actionField       = "a"
	formatField       = "f"
	quietField        = "q"
	moreField         = "m"
	deleteField       = "d"
	transmissionField = "t"
	columnsField      = "c"
	rowsField         = "r"
	layerField        = "z"
	cursorPolicyField = "C"
	sourceXField      = "x"
	sourceYField      = "y"
	sourceWidthField  = "w"
	sourceHeightField = "h"

	transmitAction = "t"
	placeAction    = "p"
	deleteAction   = "d"
	queryAction    = "q"

	deletePlacement = "i"
	deleteImageData = "I"
	directData      = "d"
)

const (
	pngFormat       = formatField + "=100"
	suppressReplies = quietField + "=2"
	preserveCursor  = cursorPolicyField + "=1"
	transmitPrefix  = kittyStart + actionField + "=" + transmitAction + "," + pngFormat + ","
	transmitFormat  = transmitPrefix + imageIDField + "=%d," + suppressReplies + "," + moreField + "="
	uploadFormat    = transmitPrefix + imageNumberField + "=%d," + moreField + "="
	continuePrefix  = kittyStart + moreField + "="
	lastChunk       = "0;"
	moreChunks      = "1;"
	placeFormat     = kittyStart + actionField + "=" + placeAction + "," + imageIDField + "=%d," + placementField + "=%d%s," +
		columnsField + "=%d," + rowsField + "=%d," + layerField + "=%d," + preserveCursor + "," + suppressReplies + ";" + kittyEnd
	cropFormat  = "," + sourceXField + "=%d," + sourceYField + "=%d," + sourceWidthField + "=%d," + sourceHeightField + "=%d"
	eraseFormat = kittyStart + actionField + "=" + deleteAction + "," + deleteField + "=" + deletePlacement + "," +
		imageIDField + "=%d," + placementField + "=%d," + suppressReplies + ";" + kittyEnd
	releaseFormat = kittyStart + actionField + "=" + deleteAction + "," + deleteField + "=" + deleteImageData + "," +
		imageIDField + "=%d," + suppressReplies + ";" + kittyEnd
	queryFormat = kittyStart + imageIDField + "=%d," + actionField + "=" + queryAction + "," + transmissionField + "=" + directData + "," +
		pngFormat + ";%s" + kittyEnd
)
