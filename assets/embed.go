// Package assets embeds the files msct reads at run time: the game font
// descriptions, the party bar shape, the potion bar item table, the throwing
// stars' fingerprints, the status
// bar reference picture, the overlay's typeface, and the notices that must
// travel with them. See README.md for what each file is and NOTICE.md for
// the licence notices.
//
// Nothing here is parsed: entity's Parse constructors take the bytes, and
// the result is injected into the domain.
package assets

import "embed"

// FS holds the embedded files under the same paths as in this folder, such
// as "exp_font.json" and "fonts/Manrope.ttf". filter_bar.npz is not
// embedded; filter_bar.bar.png is the same picture.
//
//go:embed NOTICE.md
//go:embed exp_font.json party_shapes.json potion_table.json star_table.json
//go:embed filter_bar.bar.png
//go:embed fonts_v2/badge.json fonts_v2/mesos.json fonts_v2/potion_count.json
//go:embed fonts/Manrope.ttf fonts/ManropeSemiBold.ttf fonts/ManropeBold.ttf fonts/ManropeExtraBold.ttf fonts/OFL.txt
var FS embed.FS
