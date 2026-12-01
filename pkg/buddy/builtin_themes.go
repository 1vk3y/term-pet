package buddy

// BuiltinThemes returns the bundled flagship Terminal Buddy themes included in
// the public minimal release ("monster" and "fire"). Each theme uses a strict
// 22x16 TrueColor half-block pixel canvas (rendering to 22 cols x 8 terminal rows)
// with Dark/Light perceptual color adaptation and 5 states x 4 frames.
func BuiltinThemes() []*Theme {
	return []*Theme{
		pixelMonsterTheme(),
		pixelFireTheme(),
	}
}
