package app

// The picture formats whose size and pixels the server reads, as an uploaded
// picture's preview does, registered once for the package.
import (
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	_ "golang.org/x/image/webp"
)
